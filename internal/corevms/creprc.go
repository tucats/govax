package corevms

import (
	"strings"
	"errors"
	"slices"

	"github.com/tucats/govax/internal/cpu"
	"github.com/tucats/govax/internal/lnm"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// $CREPRC, creating a process (docs/planning/PHASE-45 - create and delete
// process.md, subtask 4).
//
// A VMS program starts another process with the Create Process service:
//
//	SYS$CREPRC [pidadr] ,[image] ,[input] ,[output] ,[error] ,[prvadr]
//	           ,[quota] ,[prcnam] ,[baspri] ,[uic] ,[mbxunt] ,[stsflg]
//	           ,[itemlst] ,[node]
//
// The new process runs the image named by image, with SYS$INPUT,
// SYS$OUTPUT, and SYS$ERROR translating to input, output, and error.
// Without uic it is a *subprocess*: it belongs to its creator's job, has
// its creator's UIC and user name, counts against the job's subprocess
// quota (PRCLM), and is deleted with its creator. With a uic (or the
// PRC$M_DETACH flag) it is a *detached* process, the master process of a
// job of its own (job.go).
//
// $CREPRC itself only checks its arguments and builds the process: its
// slot in the process table, its address space, stacks, and hardware
// PCB, its quotas, privileges, and priority. It returns as soon as the
// process exists, computable. Everything else happens in the new process
// the first time the scheduler runs it (Environment.Startup): defining
// its SYS$ names, finding the image, and activating it. That is VMS's
// order too, which is why an image that doesn't exist isn't $CREPRC's
// error: the new process starts, fails to activate it, and is deleted,
// its termination message giving the status.
//
// Everything here follows the VMS 5.0 System Services Reference Manual's
// $CREPRC entry, except where a comment says otherwise. Two later
// arguments, itemlst and node (an item list of process attributes, and
// another cluster node to create the process on), aren't in that manual;
// govax accepts and ignores them.
//
// Like every other part of multiprocessing, $CREPRC works only with the
// vax.process.scheduler setting on (docs/planning/PHASE-43 - processes.md, Part
// A, rule 2); with it off, it returns SS$_UNSUPPORTED.

// Status codes $CREPRC returns, besides the ones other services share.
var (
	ssUnsupported = vmsdef.Symbols["SS$_UNSUPPORTED"]
	ssIvQuotaL    = vmsdef.Symbols["SS$_IVQUOTAL"]
	ssExPrcLm     = vmsdef.Symbols["SS$_EXPRCLM"]
)

// maxEquivalenceLength is the longest image, input, output, or error
// string: longer is SS$_IVLOGNAM. (The manual's description of image
// says 63 characters, but its list of statuses says 255 for all four;
// govax takes the list's.)
const maxEquivalenceLength = 255

// The status flags (stsflg, the PRC$M_ bits) $CREPRC looks at.
var (
	prcSSRWAIT = vmsdef.Symbols["PRC$M_SSRWAIT"]
	prcPSWAPM  = vmsdef.Symbols["PRC$M_PSWAPM"]
	prcNOACNT  = vmsdef.Symbols["PRC$M_NOACNT"]
	prcBATCH   = vmsdef.Symbols["PRC$M_BATCH"]
	prcNETWRK  = vmsdef.Symbols["PRC$M_NETWRK"]
	prcDETACH  = vmsdef.Symbols["PRC$M_DETACH"]
	prcCLISPEC = vmsdef.Symbols["PRC$M_CLISPEC"]
)

// validCreateFlags are the stsflg bits $PRCDEF defines: bits 0 through
// PRC$V_TCB, VMS 7.3's highest. Any other bit is reserved, and setting
// one is SS$_IVSTSFLG. (The 5.0 manual stops at bit 10; the later bits
// are VMS 7.3's definitions, which govax accepts.)
var validCreateFlags = uint32(1)<<(vmsdef.Symbols["PRC$V_TCB"]+1) - 1

// A new process's kernel and executive stacks, in pages:
// INITIALIZE/MEMORY's defaults for process 1's (its /KSP and /ESP;
// docs/MODE-STACKS.md), whatever sizes process 1's were given. (Its
// supervisor stack is SupervisorStackPages of its P1, and its page
// tables are sized by newSpaceSizes.)
const (
	newKernelStackPages = 4
	newModeStackPages   = 8
)

// ProcessStartup is what a created process still has to do before it
// runs its image, as $CREPRC asked: the image to activate, and the
// equivalence strings of its SYS$INPUT, SYS$OUTPUT, and SYS$ERROR
// logical names (empty when not given).
//
// CLI, when set, starts a command interpreter in the process instead of
// an image (cliprocess.go): LIB$SPAWN sets it, and a $CREPRC of
// LOGINOUT gets one reading SYS$INPUT.
type ProcessStartup struct {
	Image, Input, Output, Error string
	CLI                         *CLIStartup

	// SharedOutput is the creator's process-permanent file the process's
	// SYS$OUTPUT writes to as well, when LIB$SPAWN gave it none of its
	// own in a command procedure with an /OUTPUT file (spawnDefault).
	SharedOutput *rms.PermanentEntry

	// LogicalStreams says the SYS$ names are plain logical names, their
	// values the strings as given, nothing opened (CreateRequest's
	// LogicalStreams).
	LogicalStreams bool
}

// QuotaItem is one entry of $CREPRC's quota list: a PQL$_ code and the
// value asked for.
type QuotaItem struct {
	Code, Value uint32
}

// CreateRequest is a $CREPRC call's arguments, read from the caller's
// memory: what CreateProcess needs to create the process.
type CreateRequest struct {
	// Image, Input, Output, and Error are the image and the SYS$ names'
	// equivalence strings (ProcessStartup).
	Image, Input, Output, Error string

	// Name is the process name, 1 to 15 characters; empty for none.
	Name string

	// Privileges is the privilege mask asked for, if HasPrivileges.
	// Without it the process gets its creator's current privileges.
	Privileges    uint64
	HasPrivileges bool

	// Quotas are the quota list's entries, in order.
	Quotas []QuotaItem

	// BasePriority is baspri; UIC is uic (0: a subprocess, unless Flags
	// has PRC$M_DETACH); TerminationMailbox is mbxunt, a mailbox unit
	// number (0: none); Flags is stsflg.
	BasePriority, UIC, TerminationMailbox, Flags uint32

	// jobController says the job controller asks (batch.go): it may give
	// the process anything, so no privilege is asked of the creator and
	// nothing asked for is held to the creator's.
	jobController bool

	// terminal is the terminal a detached process the job controller
	// creates logs in on (interactive.go): the process's own, its job
	// the terminal's owner. nil: the creator's terminal, as before, and a
	// process with no terminal device of its own.
	terminal *Terminal

	// NoTerminal makes a process with no terminal at all, whatever its
	// creator's: RUN (Process)'s, subprocess or detached, which VMS
	// starts with no TT and no tie to its creator's line
	// (docs/planning/PHASE-174 - RUN process.md, Decision 9). Its
	// creator's hang-up, logout, and Ctrl/Y don't reach it, and what it
	// writes to no stream goes nowhere.
	NoTerminal bool

	// LogicalStreams makes Input, Output, and Error plain logical names
	// in the process's table, executive mode, each the string as given,
	// with TT the input's, and nothing opened: a stream not given isn't
	// defined (the phase doc's Decision 4, as VMS 7.1's $CREPRC of an
	// image did). A program's write opens the name through RMS, as any
	// file. Without it, govax opens each as a process-permanent file, as
	// LOGINOUT does (ppfstart.go). LOGINOUT's processes open them
	// whatever this says.
	LogicalStreams bool

	// Authorize, for a detached process of LOGINOUT, logs it in from the
	// authorization file as the creator's user, as RUN/AUTHORIZE asks
	// (PRC$M_NOUAF clear; docs/planning/PHASE-174 - RUN process.md,
	// Decision 5): the account's quotas, privileges, priority, and
	// home, and its login procedures, as a batch job's login has them.
	// A relative /INPUT or /OUTPUT is the home's, LOGINOUT opening them
	// after it has set the default (unconfirmed, the probe's L02). A
	// program's $CREPRC of LOGINOUT doesn't set it: it starts as before.
	Authorize bool
}

// serviceSysCreprc is SYS$CREPRC. It reads the arguments (SS$_ACCVIO for
// a string, descriptor, privilege mask, or quota list it can't read;
// SS$_IVLOGNAM for a process name of 0 or more than 15 characters, or a
// string longer than 255; SS$_IVQUOTAL for a quota list with a code
// $PQLDEF doesn't define), checks that it can write the PID at pidadr
// (SS$_ACCVIO), and leaves the rest to CreateProcess. On success the new
// process's PID is written to pidadr.
func serviceSysCreprc(env *Environment, argv []uint32) (uint32, error) {
	if !env.ProcessSettings.Scheduler {
		return ssUnsupported, nil
	}

	req := CreateRequest{
		BasePriority:       optArg(argv, 8),
		UIC:                optArg(argv, 9),
		TerminationMailbox: optArg(argv, 10) & 0xFFFF, // a word, by value
		Flags:              optArg(argv, 11),
	}

	// The four strings: an omitted one is empty.
	for i, s := range []*string{&req.Image, &req.Input, &req.Output, &req.Error} {
		addr := optArg(argv, 1+i)
		if addr == 0 {
			continue
		}

		text, ok, err := strGet(env, addr, maxEquivalenceLength)

		switch {
		case err != nil:
			return ssAccVio, nil
		case !ok:
			return ssIvLogNam, nil
		}

		*s = text
	}

	if prcnam := optArg(argv, 7); prcnam != 0 {
		name, ok, err := strGet(env, prcnam, maxProcessNameLength)

		switch {
		case err != nil:
			return ssAccVio, nil
		case !ok || name == "":
			return ssIvLogNam, nil
		}

		req.Name = name
	}

	if prvadr := optArg(argv, 5); prvadr != 0 {
		mask, err := env.mem.LoadQuadword(env.cpu, prvadr)
		if err != nil {
			return ssAccVio, nil
		}

		req.Privileges, req.HasPrivileges = mask, true
	}

	if quota := optArg(argv, 6); quota != 0 {
		items, st := env.readQuotaList(quota)
		if st != 0 {
			return st, nil
		}

		req.Quotas = items
	}

	pidadr := optArg(argv, 0)
	if pidadr != 0 && !env.canWriteLongword(pidadr) {
		return ssAccVio, nil
	}

	child, st := env.CreateProcess(req)
	if st != ssNormal {
		return st, nil
	}

	if pidadr != 0 {
		// canWriteLongword said this works; if it fails after all, the
		// process exists anyway, as VMS's would.
		_ = env.mem.StoreLongword(env.cpu, pidadr, child.Process.PID)
	}

	return ssNormal, nil
}

// maxQuotaItems bounds how many entries readQuotaList reads, so a list
// with no PQL$_LISTEND in memory full of valid codes still ends: more
// than this is SS$_IVQUOTAL. A real list names each of the 14 quotas
// at most a few times.
const maxQuotaItems = 1024

// readQuotaList reads the quota list at addr: entries of a one-byte
// PQL$_ code followed by a longword value, ended by a PQL$_LISTEND byte
// (0). SS$_ACCVIO if it can't be read, SS$_IVQUOTAL for a code $PQLDEF
// doesn't define.
func (env *Environment) readQuotaList(addr uint32) ([]QuotaItem, uint32) {
	var items []QuotaItem

	for range maxQuotaItems {
		code, err := env.mem.LoadByte(env.cpu, addr)
		if err != nil {
			return nil, ssAccVio
		}

		if uint32(code) == pqlListEnd {
			return items, 0
		}

		if _, ok := quotasByCode[uint32(code)]; !ok {
			return nil, ssIvQuotaL
		}

		value, err := env.mem.LoadLongword(env.cpu, addr+1)
		if err != nil {
			return nil, ssAccVio
		}

		items = append(items, QuotaItem{Code: uint32(code), Value: value})
		addr += 5
	}

	return nil, ssIvQuotaL
}

// canWriteLongword reports whether the caller can write the longword at
// addr. It reads the longword and writes the same value back, so memory
// doesn't change: VMS probes an output argument before it does anything
// it would have to undo.
func (env *Environment) canWriteLongword(addr uint32) bool {
	v, err := env.mem.LoadLongword(env.cpu, addr)
	if err != nil {
		return false
	}

	return env.mem.StoreLongword(env.cpu, addr, v) == nil
}

// CreateProcess creates the process req describes, as env's process
// asked: $CREPRC's checks and creation, without reading the caller's
// memory. It returns the new process and SS$_NORMAL, or nil and the
// status of the first check that failed, with nothing created:
//
//   - SS$_UNSUPPORTED: the vax.process.scheduler setting is off.
//   - SS$_IVSTSFLG: Flags has a reserved bit set.
//   - SS$_BADPARAM: BasePriority is above 31.
//   - SS$_IVLOGNAM: Name is longer than 15 characters, or a string
//     longer than 255.
//   - SS$_IVQUOTAL: a quota code $PQLDEF doesn't define.
//   - SS$_NOPRIV: the creator lacks a privilege the request needs
//     (checkCreatePrivileges).
//   - SS$_EXPRCLM: a detached process would be one more than the user's
//     MAXDETACH allows (DetachedProcesses), the creator without DETACH
//     and CMKRNL.
//   - SS$_DUPLNAM: another process in the new process's UIC group has
//     Name.
//   - SS$_EXQUOTA: the job already has as many subprocesses as its
//     PRCLM quota allows, or the CPU time a subprocess takes out of its
//     creator's limit would leave the creator none (resolveQuotas).
//   - SS$_NOSLOT: the process table is full, or there is no room in the
//     S0 pool for the process's page tables, stacks, and PCB (or no pool
//     at all: VMINIT hasn't run). The manual's SS$_INSFMEM is for
//     dynamic memory, which Go provides.
//
// The new process is computable, with its Startup pending. It has its
// own address space (page tables the size of its creator's, with the P1
// vector mapped), its own privileged stacks and hardware PCB (whose PC
// the startup sets), the quotas resolveQuotas works out, the privileges
// asked for (limited to its creator's unless the creator holds SETPRV),
// and the base priority asked for (no higher than its creator's unless
// the creator holds ALTPRI). It shares its creator's terminal.
func (env *Environment) CreateProcess(req CreateRequest) (*Environment, uint32) {
	if !env.ProcessSettings.Scheduler {
		return nil, ssUnsupported
	}

	if req.Flags&^validCreateFlags != 0 {
		return nil, ssIvStsFlg
	}

	if len(req.Name) > maxProcessNameLength {
		return nil, ssIvLogNam
	}

	for _, s := range []string{req.Image, req.Input, req.Output, req.Error} {
		if len(s) > maxEquivalenceLength {
			return nil, ssIvLogNam
		}
	}

	for _, item := range req.Quotas {
		if _, ok := quotasByCode[item.Code]; !ok {
			return nil, ssIvQuotaL
		}
	}

	// A base priority above 31 is refused rather than cut to its low five
	// bits: VMS 7.1 crashed on one, and govax's rule is the author's
	// (docs/planning/PHASE-174 - RUN process.md, Decision 3; a deliberate
	// difference, docs/DEVIATIONS.md).
	if req.BasePriority > maxPriority {
		return nil, ssBadParam
	}

	creator := env.Process
	detached := req.UIC != 0 || req.Flags&prcDETACH != 0

	uic := creator.UIC
	if req.UIC != 0 {
		uic = req.UIC
	}

	if !req.jobController {
		if st := env.checkCreatePrivileges(req, uic, detached); st != 0 {
			return nil, st
		}
	}

	// A user's detached processes are limited to its MAXDETACH (0 for no
	// limit), unless the creator has DETACH or CMKRNL (the phase doc's
	// Decision 10): those alive now, not its interactive and batch jobs,
	// nor its subprocesses (VMS 7.1, T06).
	if detached && !req.jobController && creator.LastLogin.MaxDetach != 0 &&
		!env.holdsPrivilege(ruleCreprcMaxDetach) && env.System.DetachedProcesses(creator.Username) >= int(creator.LastLogin.MaxDetach) {
		return nil, ssExPrcLm
	}

	// RUN/AUTHORIZE's login is LOGINOUT's look at the account, which may
	// refuse it (a disabled account): the refusal is $CREPRC's, before
	// any process is made (govax's choice: VMS's LOGINOUT would refuse
	// it in the new process, which RUN doesn't see).
	var login *Login

	if req.Authorize && detached && isLoginout(req.Image) {
		l, err := env.System.BeginLogin(creator.Username, false)
		if err != nil {
			if le, ok := err.(*LoginError); ok { //nolint:errorlint // BeginLogin's own
				return nil, le.Status
			}

			return nil, ssAbort
		}

		// A remote process's detached LOGINOUT is a remote job's login
		// (remoteprivilege.go).
		if env.RemoteOrigin() {
			if refusal := env.System.remoteLoginRefusal(l.Record); refusal != nil {
				return nil, refusal.Status
			}

			l.RemoteJob = true
		}

		login = l
	}

	// A subprocess's name is qualified by its creator's group, a
	// detached process's by the group of its own UIC: either way, the
	// new process's group.
	if _, taken := env.FindProcessName(uic>>16, req.Name); taken {
		return nil, ssDuplNam
	}

	// With DETACH or CMKRNL, a detached process's quotas are what it asks
	// for; anything else is held to its creator's.
	independent := detached && (req.jobController || env.holdsPrivilege(ruleCreprcIndependent))

	quotas, cpuDeducted, st := resolveQuotas(&env.Sysgen, creator, req.Quotas, detached, independent)
	if st != 0 {
		return nil, st
	}

	// A new job's timer queue entries are held to what its creator has
	// left, not to its creator's limit: VMS 7.1 gave a batch job's
	// detached process 39 of the account's 40, the job's DCL holding one,
	// and a session's 28 of 30 while two wakeups that its RUN/DELAY
	// commands had scheduled were pending (testdata/run174's T02 and
	// D27). The other quotas showed the creator's limits.
	if detached && !independent {
		quotas[pqlTQELM] = min(quotas[pqlTQELM], env.remainingTimers())
	}

	// The process takes its slot (and, as a subprocess, its place in
	// the job), then gets its memory; if that fails, it's taken out
	// again.
	var (
		child *Environment
		err   error
	)

	terminal := env.terminal
	if req.NoTerminal {
		terminal = nil
	}

	if detached {
		child, err = env.newDetachedProcess(req.terminal, req.NoTerminal)
	} else {
		child, err = newSubprocessOn(env, terminal)
	}

	if err != nil {
		var ve vmserrors.VMSError
		if errors.As(err, &ve) {
			return nil, ve.Status
		}

		return nil, ssNoSlot
	}

	if !env.buildProcessMemory(child) {
		env.RemoveProcess(child)

		return nil, ssNoSlot
	}

	// A detached process's job gets its logical-name table now that the
	// process is sure to exist; the table goes when the process is
	// deleted (endJob).
	if detached {
		table := env.Logicals.NewJobTable(uic)
		child.Logicals = env.Logicals.NewProcessView(uic, table)
		child.Process.Job.LogicalTable = table
	}

	env.inheritDefaults(child)

	p := child.Process
	p.UIC = uic
	p.Name = req.Name
	p.CreateFlags = req.Flags

	// A process $CREPRC makes has no terminal: VMS 7.1's SHOW PROCESS of
	// one showed none (testdata/priv94's SEE sections). A login's process
	// is on its terminal, whose owner its job becomes.
	p.Terminal = ""

	if t := req.terminal; t != nil {
		p.Terminal = t.device + ":"
		t.owner = p.Job
	}

	child.noTerminal = req.NoTerminal && req.terminal == nil

	// The account's facts a login gave the creator are the new process's
	// too: VMS 7.1's LOGINOUT process without /AUTHORIZE had its
	// creator's JPI$_MAXDETACH (the phase doc's A.7, T05N).
	p.LastLogin = creator.LastLogin
	p.TerminationMailbox = req.TerminationMailbox
	p.ResourceWaitDisabled = req.Flags&prcSSRWAIT != 0
	p.SwappingDisabled = req.Flags&prcPSWAPM != 0
	p.failureExceptions[registers.User] = req.Flags&prcSSFEXCU != 0

	applyQuotas(p, quotas, detached)

	if detached {
		child.setJobTableQuota()
	}

	p.MinWSCount = env.Sysgen.MinWSCount
	p.MaxSysGroup = env.Sysgen.MaxSysGroup

	// The default file protection is the creator's (docs/planning/PHASE-93 -
	// file protection.md, Decision 3). A subprocess holds its owner's
	// rights; a detached process logs in on no terminal and holds none
	// (unconfirmed: which environmental identifiers VMS gives a detached
	// process, with LOGINOUT or without).
	p.DefaultProtection = creator.DefaultProtection
	p.Rights = nil

	if !detached {
		p.Rights = slices.Clone(creator.Rights)
	}

	creator.CPULimit -= cpuDeducted
	p.cpuDeducted = cpuDeducted

	// Privileges: those asked for (or, if none were, the creator's
	// current ones), but only the creator's own unless it may give any
	// (SETPRV). They are all three of the new process's masks: it is
	// authorized for them alone, as VMS 7.1 gave them
	// (testdata/priv94's cases 203 to 211, the phase doc's A.4).
	privileges := creator.CurrentPrivileges
	if req.HasPrivileges {
		privileges = req.Privileges
	}

	if privileges&^creator.CurrentPrivileges != 0 && !env.holdsPrivilege(ruleCreprcPrivileges) {
		privileges &= creator.CurrentPrivileges
	}

	p.AuthorizedPrivileges, p.ProcessPrivileges, p.CurrentPrivileges = privileges, privileges, privileges

	// The base priority: baspri (0 to 31, checked above), no higher than
	// the creator's own without ALTPRI. (An omitted baspri is 0, the
	// lowest.)
	pri := req.BasePriority
	if pri > creator.BasePriority && !env.holdsPrivilege(ruleCreprcHigherPriority) {
		pri = creator.BasePriority
	}

	// The authorized priority is the base priority: VMS 7.1 reported 6
	// for a child created at 6, and 2 for RUN/DETACHED/PRIORITY=2 from a
	// creator at 4 (docs/planning/PHASE-174 - RUN process.md, D14).
	p.BasePriority, p.Priority, p.AuthorizedPriority = pri, pri, pri

	if err := env.sched.SetBasePriority(handle(child), int(pri)); err == nil {
		env.requestReschedule()
	}

	child.Startup = &ProcessStartup{Image: req.Image, Input: req.Input, Output: req.Output, Error: req.Error,
		LogicalStreams: req.LogicalStreams}

	if login != nil {
		env.authorizeLogin(child, req, login)
	}

	return child, ssNormal
}

// authorizeLogin logs child, a detached LOGINOUT process RUN/AUTHORIZE
// made, in as the account l is (CreateRequest's Authorize): LogIn gives
// it the account's identity, privileges, priority, and quotas, its name
// stays the one it was given, and its DCL is to set the account's home
// and run its login procedures before it reads its input.
func (env *Environment) authorizeLogin(child *Environment, req CreateRequest, l *Login) {
	child.LogIn(l)

	p := child.Process
	p.Name = req.Name
	p.CreateFlags = req.Flags

	if err := env.sched.SetBasePriority(handle(child), int(p.BasePriority)); err == nil {
		env.requestReschedule()
	}

	r := l.Record
	home := strings.TrimSpace(r.Device)

	if home != "" && !strings.HasSuffix(home, ":") {
		home += ":"
	}

	home += strings.TrimSpace(r.Directory)

	st := child.Startup
	st.Input, st.Output, st.Error = inHome(home, st.Input), inHome(home, st.Output), inHome(home, st.Error)
	st.CLI = &CLIStartup{Login: true, Authorized: &InteractiveLogin{
		LGICMD: r.LGICMD, Device: r.Device, Directory: r.Directory,
	}}
}

// inHome is spec, a stream's name, in the directory home when it names
// no device or directory of its own; spec as it is otherwise, and when
// it is empty.
func inHome(home, spec string) string {
	if spec == "" || home == "" || strings.ContainsAny(spec, ":[<") {
		return spec
	}

	return home + spec
}

// checkCreatePrivileges returns SS$_NOPRIV if env may not create the
// process req asks for, with UIC uic, detached or not; 0 if it may. The
// manual's rules:
//
//   - DETACH or CMKRNL to create a detached process with a UIC other
//     than p's own, a batch process (PRC$M_BATCH), or a network process
//     (PRC$M_NETWRK);
//   - NETMBX too, for a network process;
//   - PSWAPM to disable swapping (PRC$M_PSWAPM), and NOACNT to disable
//     accounting (PRC$M_NOACNT);
//   - DETACH (VMS 7.1's IMPERSONATE) for a trusted process (PRC$M_TCB),
//     as VSI's page says and VMS 7.1 refused TESTER's /TRUSTED
//     (docs/planning/PHASE-174 - RUN process.md, A.7, 3).
//
// The rules for privileges and priority beyond its own (SETPRV, ALTPRI)
// don't refuse: what's asked for is reduced instead.
func (env *Environment) checkCreatePrivileges(req CreateRequest, uic uint32, detached bool) uint32 {
	checks := []struct {
		applies bool
		rule    *PrivilegeRule
	}{
		{detached && uic != env.Process.UIC, ruleCreprcOtherUIC},
		{req.Flags&(prcBATCH|prcNETWRK) != 0, ruleCreprcBatchNetwork},
		{req.Flags&prcNETWRK != 0, ruleCreprcNetwork},
		{req.Flags&prcPSWAPM != 0, ruleCreprcPSWAPM},
		{req.Flags&prcNOACNT != 0, ruleCreprcNOACNT},
		{req.Flags&prcTCB != 0, ruleCreprcTrusted},
	}

	for _, c := range checks {
		if !c.applies {
			continue
		}

		if st := env.requirePrivilege(c.rule); st != 0 {
			return st
		}
	}

	return 0
}

// newDetachedProcess adds a new detached process to the process table:
// the master process of a new job, with no owner, and env's user name
// and account (it has no logical names yet; CreateProcess gives it its
// view once its memory is built), on terminal, or, if nil, on env's
// terminal, unless none says it has none. SS$_NOSLOT if the table is
// full.
func (env *Environment) newDetachedProcess(terminal *Terminal, none bool) (*Environment, error) {
	if terminal == nil && !none {
		terminal = env.terminal
	}

	child := newEnvironment(env.System, nil, terminal)
	if err := env.addProcess(child); err != nil {
		return nil, err
	}

	p := child.Process
	p.Job = newJob(p.PID)
	p.Job.remote = env.RemoteOrigin() // the creator's origin (Job.remote)
	p.Username, p.Account = env.Process.Username, env.Process.Account

	return child, nil
}

// buildProcessMemory gives child its address space, privileged stacks,
// and hardware PCB, from the S0 pool, and writes the PCB a first
// dispatch loads: the stacks' and address space's registers, user mode,
// and PC 0 for now (the process's startup decides where the image
// starts). With paging on its table area holds VIRTUALPAGECNT entries
// (newSpaceSizes); with paging off its regions are the size of env's,
// which never change. It reports whether it could; if it couldn't,
// whatever it allocated is the process's (charged to its PID), for
// RemoveProcess to free.
func (env *Environment) buildProcessMemory(child *Environment) bool {
	if env.s0 == nil || env.Space == nil {
		return false
	}

	pid := child.Process.PID

	p0, p1 := env.newSpaceSizes()

	space, err := env.BuildAddressSpace(pid, p0, p1)
	if err != nil {
		return false
	}

	child.Space = space

	stacks, err := env.BuildStacks(pid, newKernelStackPages, newModeStackPages)
	if err != nil {
		return false
	}

	child.Stacks = stacks

	var psl registers.PSL

	psl.SetCurMod(registers.User)
	psl.SetPrvMod(registers.User)

	start := InitialPCB(space, stacks, 0, psl)

	return cpu.WritePCB(env.mem, stacks.PCBB, &start) == nil
}

// newSpaceSizes is the P0 and P1 sizes a process env creates is given
// (BuildAddressSpace). With paging on, a table area of VIRTUALPAGECNT
// entries (vax.sysgen.virtualpagecnt, by default VMINIT's /P0 plus /P1:
// process 1's area), as VMS gives every process (the book's 16.2.1.1),
// split so that P1 starts as it does in process 1, with every page from
// UserStackTop up (InitialLengths); the regions then share the area as
// they grow. With paging off, env's own sizes, which never change.
func (env *Environment) newSpaceSizes() (p0, p1 uint32) {
	if env.mem.Paging() == nil {
		return env.Space.P0LR, env.Space.P1Pages()
	}

	entries := env.Sysgen.VirtualPageCount
	if entries == 0 {
		entries = env.Space.Entries
	}

	p1 = min(entries, regionPages-userStackTopPage)

	return entries - p1, p1
}

// ProcessS0Pages is how many pages of the S0 pool a process env creates
// takes (buildProcessMemory): its table area, its kernel and executive
// stacks with their guard page, and its hardware PCB. A multiuser system checks its
// user limit against the pool with it.
func (env *Environment) ProcessS0Pages() uint32 {
	if env.Space == nil {
		return 0
	}

	p0, p1 := env.newSpaceSizes()

	return tablePages(p0) + tablePages(p1) + newKernelStackPages + 1 + newModeStackPages + 1
}

// inheritDefaults gives child, a new process, its creator env's default
// device and directory: env's SYS$DISK, if its process table has one, in
// child's process table at the same access mode (RUN (Process)'s image
// moves it to executive mode, defineStreamNames), and a copy of env's RMS
// session, with its default directory. VMS hands both to a new process
// in the block $CREPRC builds for it (the process quota block), so the
// new process starts where its creator was when it was created, and
// later changes on either side don't reach the other. (Which of the
// creator's other process logical names a new process gets: none, by
// the manual's silence; unconfirmed.)
func (env *Environment) inheritDefaults(child *Environment) {
	if e, err := env.Logicals.Translate(lnm.ProcessTableName, sysDiskName, lnm.User, 0); err == nil {
		_, _ = child.Logicals.Define(lnm.ProcessTableName, sysDiskName, e.Mode, 0, slices.Clone(e.Equivalences))
	}

	if env.Session != nil {
		child.UseSession(env.Session.ForProcess(child.Logicals))
	}
}

// sysDiskName is the logical name whose translation is a process's
// default device.
const sysDiskName = "SYS$DISK"
