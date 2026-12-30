package corevms

import (
	"fmt"

	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/sched"
	"github.com/tucats/govax/internal/vmsdef"
)

// $GETJPI and $GETJPIW (docs/planning/PHASE-26 - more system services.md,
// extended to every process by docs/planning/PHASE-45 - create and delete
// process.md, subtask 10): information about a process, read from its
// corevms.Process. A request names the caller (no process given), a process by
// PID or name (processTarget), or scans the process table with a wildcard.

// Status codes $GETJPI returns.
var (
	ssNonExpr      = vmsdef.Symbols["SS$_NONEXPR"]
	ssNoMoreProc   = vmsdef.Symbols["SS$_NOMOREPROC"]
	jpiChain       = uint16(vmsdef.Symbols["JPI$_CHAIN"])
	jpiInteractive = vmsdef.Symbols["JPI$K_INTERACTIVE"]
	jpiLocal       = vmsdef.Symbols["JPI$K_LOCAL"]
	jpiDetached    = vmsdef.Symbols["JPI$K_DETACHED"]
	jpiOther       = vmsdef.Symbols["JPI$K_OTHER"]
	jpiBatch       = vmsdef.Symbols["JPI$K_BATCH"]
	jpiRemote      = vmsdef.Symbols["JPI$K_REMOTE"]
)

// Wildcard $GETJPI contexts, the longword at pidadr. VMS starts a
// wildcard scan at -1 and keeps its own position there between calls;
// programs loop until SS$_NOMOREPROC without interpreting it. After a
// process the longword holds jpiContext | its process table index (VMS 7.1
// left 0xFFFF0001, 0xFFFF0005, ... for processes 00000101, 00000105, ...,
// testdata/mp/probe2), and the next call looks from the index after it:
// no real PID has 0xFFFF in its high bits (a PID has 21 bits). The scan
// visits the table in index order, skipping processes the caller may not
// look at (mayAffect), and ends with SS$_NOMOREPROC, leaving the longword
// as it was.
const (
	jpiWildcard = 0xFFFFFFFF
	jpiContext  = 0xFFFF0000
)

// maxProcessNameLength is the longest process name $GETJPI's prcnam
// accepts (SS$_IVLOGNAM beyond it).
const maxProcessNameLength = 15

// jpiItemsByName is the item-code registry, keyed by $JPIDEF name: what
// each supported item returns. Items not here are SS$_BADPARAM. The
// working-set items read corevms.Process's quota fields; JPI$_WSSIZE reports
// the current limit $ADJWSL adjusts, since govax has no real working set.
// The AST items describe Process.ast (see astModeMask), and JPI$_STATE is
// the scheduler's state for the process. The count items (JPI$_ASTCNT,
// BIOCNT, DIOCNT, BYTCNT, FILCNT, TQCNT, ENQCNT) are what is left of each
// quota, derived from what is outstanding (quotause.go); JPI$_BYTLM is
// the limit as a temporary mailbox lowers it. The job items (JPI$_MASTER_PID,
// JPI$_JOBPRCCNT, JPI$_PRCLM, and the pooled quotas' limits) read the
// process's Job (job.go); JPI$_OWNER and JPI$_PRCCNT its own PCB fields.
// JPI$_BIOLM, JPI$_DIOLM, JPI$_CPULIM, JPI$_CREPRC_FLAGS, and JPI$_TMBU
// are what $CREPRC gave the process (creprc.go); JPI$_LOGINTIM is when
// the process table took it in. JPI$_IMAGNAME is the running image's
// file specification, empty when none runs (Process.ImageName).
var jpiItemsByName = map[string]func(env *Environment) itemValue{
	"JPI$_ACCOUNT":      func(env *Environment) itemValue { return itemPadded(env.Process.Account, 8) },
	"JPI$_ASTACT":       func(env *Environment) itemValue { return itemLong(astModeMask(env.Process.ast.active)) },
	"JPI$_ASTCNT":       func(env *Environment) itemValue { return itemLong(env.remainingASTs()) },
	"JPI$_ASTEN":        func(env *Environment) itemValue { return itemLong(astModeMask(env.Process.ast.enabled)) },
	"JPI$_ASTLM":        func(env *Environment) itemValue { return itemLong(env.Process.ASTLimit) },
	"JPI$_AUTHPRI":      func(env *Environment) itemValue { return itemLong(env.Process.AuthorizedPriority) },
	"JPI$_AUTHPRIV":     func(env *Environment) itemValue { return itemQuad(env.Process.AuthorizedPrivileges) },
	"JPI$_CURPRIV":      func(env *Environment) itemValue { return itemQuad(env.Process.CurrentPrivileges) },
	"JPI$_IMAGNAME":     func(env *Environment) itemValue { return itemString(env.Process.ImageName) },
	"JPI$_IMAGPRIV":     func(env *Environment) itemValue { return itemQuad(env.Process.ImagePrivileges) },
	"JPI$_PROCPRIV":     func(env *Environment) itemValue { return itemQuad(env.Process.ProcessPrivileges) },
	"JPI$_PRI":          func(env *Environment) itemValue { return itemLong(env.currentPriority()) },
	"JPI$_CPUTIM":       func(env *Environment) itemValue { return itemLong(uint32(env.CPUTime(env) / 100_000)) }, // 10ms units
	"JPI$_PRIB":         func(env *Environment) itemValue { return itemLong(env.Process.BasePriority) },
	"JPI$_STATE":        func(env *Environment) itemValue { return itemLong(env.schedulingState()) },
	"JPI$_CLINAME":      func(env *Environment) itemValue { return itemString(env.Process.CLIName) },
	"JPI$_DFWSCNT":      func(env *Environment) itemValue { return itemLong(env.Process.WSDefault) },
	"JPI$_EFCS":         func(env *Environment) itemValue { return itemLong(env.Process.LocalEventFlags[0]) },
	"JPI$_EFCU":         func(env *Environment) itemValue { return itemLong(env.Process.LocalEventFlags[1]) },
	"JPI$_GRP":          func(env *Environment) itemValue { return itemLong(env.Process.UICGroup()) },
	"JPI$_MSGMASK":      func(env *Environment) itemValue { return itemLong(env.MessageMask()) },
	"JPI$_JOBTYPE":      func(env *Environment) itemValue { return itemLong(env.jobType()) },
	"JPI$_MASTER_PID":   func(env *Environment) itemValue { return itemLong(env.Process.Job.MasterPID) },
	"JPI$_MEM":          func(env *Environment) itemValue { return itemLong(env.Process.UICMember()) },
	"JPI$_MODE":         func(env *Environment) itemValue { return itemLong(env.jobMode()) },
	"JPI$_OWNER":        func(env *Environment) itemValue { return itemLong(env.Process.Owner) },
	"JPI$_PRCCNT":       func(env *Environment) itemValue { return itemLong(env.Process.SubprocessCount) },
	"JPI$_PRCLM":        func(env *Environment) itemValue { return itemLong(env.Process.Job.SubprocessLimit) },
	"JPI$_JOBPRCCNT":    func(env *Environment) itemValue { return itemLong(env.Process.Job.SubprocessCount) },
	"JPI$_BYTLM":        func(env *Environment) itemValue { return itemLong(env.byteLimit()) },
	"JPI$_BYTCNT":       func(env *Environment) itemValue { return itemLong(env.remainingBytes()) },
	"JPI$_BIOCNT":       func(env *Environment) itemValue { return itemLong(env.remainingBufferedIO()) },
	"JPI$_DIOCNT":       func(env *Environment) itemValue { return itemLong(env.remainingDirectIO()) },
	"JPI$_FILCNT":       func(env *Environment) itemValue { return itemLong(env.remainingFiles()) },
	"JPI$_TQCNT":        func(env *Environment) itemValue { return itemLong(env.remainingTimers()) },
	"JPI$_FILLM":        func(env *Environment) itemValue { return itemLong(env.Process.Job.Pooled.FILLM) },
	"JPI$_PGFLQUOTA":    func(env *Environment) itemValue { return itemLong(env.Process.Job.Pooled.PGFLQUOTA) },
	"JPI$_PAGFILCNT":    func(env *Environment) itemValue { return itemLong(uint32(int32(env.PageFileRemaining()))) },
	"JPI$_PAGFILLOC":    func(env *Environment) itemValue { return itemLong(env.pageFileLocation()) },
	"JPI$_TQLM":         func(env *Environment) itemValue { return itemLong(env.Process.Job.Pooled.TQELM) },
	"JPI$_ENQLM":        func(env *Environment) itemValue { return itemLong(env.Process.Job.Pooled.ENQLM) },
	"JPI$_ENQCNT":       func(env *Environment) itemValue { return itemLong(env.remainingLocks()) },
	"JPI$_PID":          func(env *Environment) itemValue { return itemLong(env.Process.PID) },
	"JPI$_PRCNAM":       func(env *Environment) itemValue { return itemString(env.Process.Name) },
	"JPI$_TERMINAL":     jpiTerminal,
	"JPI$_UIC":          func(env *Environment) itemValue { return itemLong(env.Process.UIC) },
	"JPI$_USERNAME":     func(env *Environment) itemValue { return itemPadded(env.Process.Username, 12) },
	"JPI$_WSAUTH":       func(env *Environment) itemValue { return itemLong(env.Process.WSAuth) },
	"JPI$_WSAUTHEXT":    func(env *Environment) itemValue { return itemLong(env.Process.WSAuthExt) },
	"JPI$_WSEXTENT":     func(env *Environment) itemValue { return itemLong(env.Process.WSExtent) },
	"JPI$_WSQUOTA":      func(env *Environment) itemValue { return itemLong(env.Process.WSQuota) },
	"JPI$_WSSIZE":       func(env *Environment) itemValue { return itemLong(env.Process.WSLimit) },
	"JPI$_PPGCNT":       func(env *Environment) itemValue { p, _ := env.residentPages(env); return itemLong(uint32(p)) },
	"JPI$_GPGCNT":       func(env *Environment) itemValue { _, g := env.residentPages(env); return itemLong(uint32(g)) },
	"JPI$_WSPEAK":       func(env *Environment) itemValue { return itemLong(env.WorkingSetPeak(env)) },
	"JPI$_FREP0VA":      func(env *Environment) itemValue { return itemLong(env.FreeP0VA()) },
	"JPI$_FREP1VA":      func(env *Environment) itemValue { return itemLong(env.FreeP1VA()) },
	"JPI$_FREPTECNT":    func(env *Environment) itemValue { return itemLong(env.FreePTECount()) },
	"JPI$_VIRTPEAK":     func(env *Environment) itemValue { return itemLong(env.VirtualPeak()) },
	"JPI$_BUFIO":        func(env *Environment) itemValue { return itemLong(env.Process.BufferedIO) },
	"JPI$_DIRIO":        func(env *Environment) itemValue { return itemLong(env.Process.DirectIO) },
	"JPI$_PAGEFLTS":     func(env *Environment) itemValue { return itemLong(env.Process.PageFaults) },
	"JPI$_VOLUMES":      func(env *Environment) itemValue { return itemLong(env.Process.VolumesMounted) },
	"JPI$_BIOLM":        func(env *Environment) itemValue { return itemLong(env.Process.BufferedIOLimit) },
	"JPI$_DIOLM":        func(env *Environment) itemValue { return itemLong(env.Process.DirectIOLimit) },
	"JPI$_CPULIM":       func(env *Environment) itemValue { return itemLong(env.Process.CPULimit) },
	"JPI$_CREPRC_FLAGS": func(env *Environment) itemValue { return itemLong(env.Process.CreateFlags) },
	"JPI$_TMBU":         func(env *Environment) itemValue { return itemLong(env.Process.TerminationMailbox) },
	"JPI$_LOGINTIM":     func(env *Environment) itemValue { return itemQuad(env.Process.LoginTime) },
	"JPI$_STS":          func(env *Environment) itemValue { return itemLong(env.statusFlags()) },
	"JPI$_STS2":         func(env *Environment) itemValue { return itemLong(env.statusFlags2()) },

	// The account's facts a login gave the process (login.go's
	// LastLogin), whose codes VMS 7.3's $JPIDEF has.
	"JPI$_LAST_LOGIN_I": func(env *Environment) itemValue { return itemQuad(env.Process.LastLogin.Interactive) },
	"JPI$_LAST_LOGIN_N": func(env *Environment) itemValue { return itemQuad(env.Process.LastLogin.NonInteractive) },
	"JPI$_MAXDETACH":    func(env *Environment) itemValue { return itemLong(env.Process.LastLogin.MaxDetach) },
	"JPI$_MAXJOBS":      func(env *Environment) itemValue { return itemLong(env.Process.LastLogin.MaxJobs) },
	"JPI$_SHRFILLM":     func(env *Environment) itemValue { return itemLong(env.Process.LastLogin.SharedFiles) },
}

// The bits of JPI$_STS (the PCB's status longword) govax sets: those VMS
// 7.1 showed (docs/planning/PHASE-174 - RUN
// process.md, A.7, 3). Every process it showed had RES, INQUAN, PHDRES,
// and bit 20 (stsAlways); RUN's flags set the others.
const (
	stsAlways  = 0x00140009
	stsPSWAPM  = 0x00000010
	stsSSFEXCU = 0x00000200
	stsSSRWAIT = 0x00000400
	stsNOACNT  = 0x00008000

	// sts2TCB is JPI$_STS2's bit for a process made trusted
	// (PRC$M_TCB, RUN/TRUSTED): VMS 7.1 showed %X10.
	sts2TCB = 0x00000010
)

// prcTCB is PRC$M_TCB, $CREPRC's trusted flag.
var prcTCB = vmsdef.Symbols["PRC$M_TCB"]

// statusFlags is JPI$_STS: stsAlways, and the bits for swapping
// disabled, user-mode system service failure exceptions, resource wait
// disabled, and accounting disabled. (Which other bits VMS sets, and
// when, is unconfirmed: the probe's processes all ran, none hibernated.)
func (env *Environment) statusFlags() uint32 {
	p := env.Process
	sts := uint32(stsAlways)

	for _, b := range []struct {
		on  bool
		bit uint32
	}{
		{p.SwappingDisabled, stsPSWAPM},
		{p.failureExceptions[registers.User], stsSSFEXCU},
		{p.ResourceWaitDisabled, stsSSRWAIT},
		{p.CreateFlags&prcNOACNT != 0, stsNOACNT},
	} {
		if b.on {
			sts |= b.bit
		}
	}

	return sts
}

// statusFlags2 is JPI$_STS2: the trusted bit alone.
func (env *Environment) statusFlags2() uint32 {
	if env.Process.CreateFlags&prcTCB != 0 {
		return sts2TCB
	}

	return 0
}

// accountJPIItems are the account facts a login gives the process
// (login.go's LastLogin), which F$GETJPI answered for every account in
// Phase 95's probe. Their $JPIDEF codes are in vmsdef's tables (^X20D,
// ^X215, ^X216), so $GETJPI answers them by code as it does every
// other item (Phase 211; they were answered by name only until then).
// The initializer of jpiItems adds them to jpiItemsByName.
var accountJPIItems = map[string]func(env *Environment) itemValue{
	"JPI$_LOGIN_FAILURES": func(env *Environment) itemValue { return itemLong(env.Process.LastLogin.LoginFailures) },
	"JPI$_LOGIN_FLAGS":    func(*Environment) itemValue { return itemLong(0) },
	"JPI$_UAF_FLAGS":      func(env *Environment) itemValue { return itemLong(env.Process.LastLogin.UAFFlags) },
}

// SetImageName records name, the file the image activator found the
// process's main image in, as the process's JPI$_IMAGNAME: the file's
// physical name, its device as the name's translation wrote it and any
// root shown ("DUA1:[000000]LNM91.EXE;1",
// "_DUA1:[LNM91.ROOT1.][SUB]LNM91.EXE;1"; VMS 7.1, testdata/lnm91), or a
// host file's path.
func (env *Environment) SetImageName(name string) {
	env.Process.ImageName = name
}

// jobClass is the class of the process's job (JobClass): its own, or,
// for a job no login made, local for process 1's job, the console's,
// and detached for any other.
func (env *Environment) jobClass() JobClass {
	j := env.Process.Job
	if j == nil {
		return JobDetached
	}

	if j.Class == JobDetached && j.MasterPID&pidIndexMask == 1 && !j.controller {
		return JobLocal
	}

	return j.Class
}

// jobType is JPI$_JOBTYPE, by the job's class: LOCAL (3), REMOTE (5),
// BATCH (2), or DETACHED (0), as VMS 7.1 reported them (testdata/usr144's
// cases J01, S03, S04). A subprocess's is its master's.
func (env *Environment) jobType() uint32 {
	switch env.jobClass() {
	case JobLocal:
		return jpiLocal
	case JobRemote:
		return jpiRemote
	case JobBatch:
		return jpiBatch
	}

	return jpiDetached
}

// jobMode is JPI$_MODE, by the job's class: INTERACTIVE for a local or
// remote login, BATCH for a batch job, OTHER for any other.
func (env *Environment) jobMode() uint32 {
	switch env.jobClass() {
	case JobLocal, JobRemote:
		return jpiInteractive
	case JobBatch:
		return jpiBatch
	}

	return jpiOther
}

// JobModeName is JPI$_MODE's name, as F$MODE returns it: INTERACTIVE,
// BATCH, or OTHER.
func (env *Environment) JobModeName() string {
	switch env.jobMode() {
	case jpiBatch:
		return "BATCH"
	case jpiInteractive:
		return "INTERACTIVE"
	}

	return "OTHER"
}

// schedulingState is JPI$_STATE: the scheduler's state code for the
// process (SCH$C_CUR, SCH$C_HIB, ...). With no scheduler installed,
// the process the CPU holds is CUR and the others COM.
func (env *Environment) schedulingState() uint32 {
	if info, ok := env.sched.Info(handle(env)); ok && env.engine != nil {
		state, _ := env.shownState(info)

		return uint32(state)
	}

	if env == env.Current() {
		return uint32(sched.StateCUR)
	}

	return uint32(sched.StateCOM)
}

// astModeMask turns a per-mode flag array (AST enabled, AST active) into
// the bit vector $GETJPI reports: bit 0 for kernel mode, 1 executive, 2
// supervisor, 3 user.
func astModeMask(modes [4]bool) uint32 {
	var mask uint32

	for mode, set := range modes {
		if set {
			mask |= 1 << mode
		}
	}

	return mask
}

// jpiItems is jpiItemsByName keyed by item code.
var jpiItems = func() map[uint16]func(*Environment) itemValue {
	out := map[uint16]func(*Environment) itemValue{}

	// The account items join the table first, so that a name and its
	// code always give the same answer.
	for name, fn := range accountJPIItems {
		jpiItemsByName[name] = fn
	}

	for name, fn := range jpiItemsByName {
		code, ok := vmsdef.Symbols[name]
		if !ok {
			panic("rtl: no $JPIDEF item code " + name)
		}

		out[uint16(code)] = fn
	}

	return out
}()

// serviceSysGetjpi is SYS$GETJPI and SYS$GETJPIW:
//
//	SYS$GETJPI[W] [efn] ,[pidadr] ,[prcnam] ,itmlst ,[iosb] ,[astadr] ,[astprm]
//
// The process is picked as the manual's Table SYS-5 says: pidadr's PID if
// it's nonzero (and then prcnam is ignored), else prcnam, else the caller.
// A zero PID at pidadr is replaced by the PID found. -1 starts a wildcard
// scan: each call goes on to the next process, SS$_NOPRIV for one the
// caller may not see, and SS$_NOMOREPROC after the last.
//
// The request completes at once, so $GETJPI and $GETJPIW behave the same:
// the event flag (efn, default 0) is cleared and then set, iosb gets the
// final status, and, if astadr isn't 0, an AST is queued to call it with
// astprm in the caller's access mode. The AST usually runs as soon as the
// service returns (docs/planning/PHASE-26 - more system services.md subtask 16).
// A call rejected before the request starts (bad efn, too few arguments, no
// such process) completes nothing: no flag, IOSB status, or AST.
func serviceSysGetjpi(env *Environment, argv []uint32) (uint32, error) {
	if len(argv) < 7 {
		return ssInsfArg, nil
	}

	efn, pidadr, prcnam, itmlst, iosb := argv[0], argv[1], argv[2], argv[3], argv[4]
	astadr, astprm := argv[5], argv[6]

	if env.cpu.DebugEnabled(registers.DebugProcess) {
		name := ""

		if prcnam != 0 {
			if s, ok, err := strGet(env, prcnam, 63); err == nil && ok {
				name = s
			}
		}

		fmt.Fprintf(env.cpu.DebugWriter(), "DEBUG(PROCESS): SYS$GETJPIW EFN=%d PRCNAM=%q\n", efn, name)
	}

	flags, bit, st := env.eventFlagWord(efn)
	if st != 0 {
		return st, nil
	}

	*flags &^= 1 << bit

	// A request with an AST needs one left of the AST limit.
	if astadr != 0 {
		if st := env.chargeAST("SYS$GETJPI"); st != 0 {
			return st, nil
		}
	}

	if iosb != 0 {
		if env.mem.StoreLongword(env.cpu, iosb, 0) != nil || env.mem.StoreLongword(env.cpu, iosb+4, 0) != nil {
			return ssAccVio, nil
		}
	}

	target, st := env.processTarget(pidadr, prcnam, true)
	if st != 0 {
		return st, nil
	}

	// Looking at another process needs GROUP or WORLD, unless it has the
	// caller's UIC.
	if st := env.mayAffect(target); st != 0 {
		return st, nil
	}

	status := env.walkItemListChain(itmlst, jpiChain, func(e itemListEntry) uint32 {
		item, ok := jpiItems[e.ItemCode]
		if !ok {
			return ssBadParam
		}

		return env.storeItem(e, item(target))
	})
	if status == 0 {
		status = ssNormal
	}

	if iosb != 0 {
		if err := env.mem.StoreLongword(env.cpu, iosb, status); err != nil {
			return ssAccVio, nil
		}
	}

	env.postFlag(efn, sched.ClassIOCompletion)

	if astadr != 0 {
		env.queueAST(astadr, astprm, uint32(env.callerMode()))
	}

	return status, nil
}

// processTarget finds the process that pidadr/prcnam — the (PID by
// reference, process name by descriptor) pair many services use to pick
// a process — name, in the system's process table (proctable.go). A PID
// wins over a name; with neither, the caller is meant. A name is looked
// for in the caller's UIC group only, since process names are unique
// only within a group. When the longword at pidadr holds 0, the target's
// PID is written back to it. It returns the target, or a status: SS$_NONEXPR
// for a process that doesn't exist, SS$_IVLOGNAM for a bad process name,
// SS$_ACCVIO for an unreadable or unwritable argument.
//
// With wildcard ($GETJPI only), a PID of -1 starts a wildcard scan and
// SS$_NOMOREPROC ends it (see jpiWildcard); other services treat -1 as
// just another PID that doesn't exist.
func (env *Environment) processTarget(pidadr, prcnam uint32, wildcard bool) (*Environment, uint32) {
	var readName func() (string, uint32)

	if prcnam != 0 {
		readName = func() (string, uint32) {
			name, ok, err := strGet(env, prcnam, maxProcessNameLength)
			if err != nil {
				return "", ssAccVio
			}

			if !ok {
				return "", ssIvLogNam
			}

			return name, 0
		}
	}

	return env.processTargetBy(pidadr, readName, wildcard)
}

// processTargetBy is processTarget with the process name given by
// readName (nil for none), which returns the name or the status that it
// can't be read; it's called only when the name is used. An empty name,
// or one longer than 15 characters, is SS$_IVLOGNAM.
func (env *Environment) processTargetBy(pidadr uint32, readName func() (string, uint32), wildcard bool) (*Environment, uint32) {
	pid := uint32(0)

	if pidadr != 0 {
		v, err := env.mem.LoadLongword(env.cpu, pidadr)
		if err != nil {
			return nil, ssAccVio
		}

		pid = v
	}

	writeBack := func(target *Environment, v uint32) (*Environment, uint32) {
		if err := env.mem.StoreLongword(env.cpu, pidadr, v); err != nil {
			return nil, ssAccVio
		}

		return target, 0
	}

	switch {
	case wildcard && (pid == jpiWildcard || pid&0xFFFF0000 == jpiContext):
		index := pid&0xFFFF + 1
		if pid == jpiWildcard {
			index = 1
		}

		// Every process, seen or not: the caller's privilege check
		// refuses one it may not see (SS$_NOPRIV), and the scan goes on
		// past it at the next call, as VMS 7.1's did (testdata/priv94's
		// cases 190 to 192).
		for ; index <= MaxProcesses; index++ {
			if next := env.procs.slots[index]; next != nil {
				return writeBack(next, jpiContext|index)
			}
		}

		return nil, ssNoMoreProc

	case pid != 0:
		target, found := env.FindProcess(pid)
		if !found {
			return nil, ssNonExpr
		}

		return target, 0
	}

	target := env

	if readName != nil {
		name, st := readName()
		if st != 0 {
			return nil, st
		}

		if name == "" || len(name) > maxProcessNameLength {
			return nil, ssIvLogNam
		}

		found := false
		if target, found = env.FindProcessName(env.Process.UICGroup(), name); !found {
			return nil, ssNonExpr
		}
	}

	if pidadr != 0 {
		return writeBack(target, target.Process.PID)
	}

	return target, 0
}

// mayAffect is the privilege check of a service that changes another
// process (VMS 5.0 System Services Reference Manual, $DELPRC's
// "Privilege Restrictions"): a process may affect itself and any process
// with its own UIC (its subprocesses among them) freely, another process
// in its UIC group with the GROUP privilege, and any process with WORLD.
// It returns 0, or SS$_NOPRIV.
func (env *Environment) mayAffect(target *Environment) uint32 {
	return env.mayAffectAt(target, env.callerMode())
}

// mayAffectAt is mayAffect for a caller in mode.
func (env *Environment) mayAffectAt(target *Environment, mode registers.AccessMode) uint32 {
	p, t := env.Process, target.Process

	switch {
	case target == env, t.UIC == p.UIC:
		return 0
	case t.UICGroup() == p.UICGroup():
		return env.requirePrivilegeAt(ruleProcessInGroup, mode)
	}

	return env.requirePrivilegeAt(ruleProcessOtherGroup, mode)
}

func registerJPIServices(t *ServiceTable) {
	t.Register("SYS$GETJPI", serviceSysGetjpi)
	t.Register("SYS$GETJPIW", serviceSysGetjpi)
}

// currentPriority is the process's current priority as $GETJPI's
// JPI$_PRI reports it: the scheduler's, which includes any boost from the
// event that ended its last wait, as VMS's does
// (docs/planning/PHASE-44 - scheduler.md).
func (env *Environment) currentPriority() uint32 {
	if info, ok := env.sched.Info(handle(env)); ok {
		return uint32(info.Priority)
	}

	return env.Process.Priority
}

// jpiTerminal is JPI$_TERMINAL: the terminal of an interactive job's
// master process. A subprocess has none to report, even one spawned on
// its owner's terminal, whose I/O goes there: VMS V7.1 gave it an empty
// string (testdata/mu151's case T09, and testdata/usr144's S03 for one
// spawned with /INPUT=NL:).
func jpiTerminal(env *Environment) itemValue {
	if env.Process.Owner != 0 {
		return itemString("")
	}

	return itemString(env.Process.Terminal)
}
