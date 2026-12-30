package corevms

import (
	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/sched"
	"github.com/tucats/govax/internal/vmsdef"
)

// The services' quota checks (docs/planning/PHASE-212 - process
// quotas.md, Decision 2).
//
// A service that uses a resource a quota limits asks first whether any
// is left, through one function per quota (chargeAST, ...), and returns
// that function's status when none is. Nothing is decremented: a count
// is derived from what is outstanding (quotause.go), so the object that
// the service goes on to make (a queued AST, a timer request, a pending
// I/O request) is the charge, and it ends when the object does.
//
// quotaCharges is the registry of those checks: which service asks about
// which quota, and the status it returns when the quota is used up. The
// statuses are the System Services manual's "Condition Values Returned"
// for each service. A check names its service, and
// TestQuotaChargesRegistry holds the table and the code to each other:
// every check in the sources has a row, every row a check, and each
// service of the table is refused at its limit with the row's status.

// quota is one of the quotas that a service's check asks about.
type quota int

const (
	quotaASTLM quota = iota // the AST limit, a process's
	quotaTQELM              // the timer queue entry limit, a job's
	quotaBIOLM              // the buffered I/O limit, a process's
	quotaDIOLM              // the direct I/O limit, a process's
	quotaBYTLM              // the buffered I/O byte limit, a job's
	quotaFILLM              // the open file limit, a job's
)

// String returns the quota's name as the authorization file has it.
func (q quota) String() string {
	return [...]string{
		quotaASTLM: "ASTLM", quotaTQELM: "TQELM", quotaBIOLM: "BIOLM", quotaDIOLM: "DIOLM", quotaBYTLM: "BYTLM",
		quotaFILLM: "FILLM",
	}[q]
}

// quotaCharge is one row of the registry: service's check of quota
// returns status when none is left. when says which calls ask.
type quotaCharge struct {
	service string
	quota   quota
	status  uint32
	when    string
}

var (
	// ssExAstLm is SS$_EXASTLM, the newer services' status for a process
	// with no AST left; the older ones return SS$_EXQUOTA.
	ssExAstLm = vmsdef.Symbols["SS$_EXASTLM"]

	// ssExBytLm is SS$_EXBYTLM, $CREMBX's status for a job without the
	// bytes for a mailbox.
	ssExBytLm = vmsdef.Symbols["SS$_EXBYTLM"]
)

// quotaCharges is the registry. A service with a W form ($QIOW, $ENQW,
// $GETDVIW, ...) is under its plain name: both forms are one routine.
var quotaCharges = []quotaCharge{
	// ASTLM. $DCLAST charges for the AST that it declares. The others
	// charge when the call asks for an AST: an astadr argument, or
	// IO$_SETMODE's attention AST. $SCHDWK has no AST, but its timer
	// queue entry is charged to the requesting process's AST limit
	// (VAX/VMS Internals and Data Structures, section 11.4.2). VMS 7.1
	// returned these statuses to the probe testdata/quo212 for $DCLAST,
	// $SETIMR, $SCHDWK, and $GETJPI; the others are the manual's.
	{"SYS$DCLAST", quotaASTLM, ssExQuota, "always"},
	{"SYS$SETIMR", quotaASTLM, ssExQuota, "with an astadr"},
	{"SYS$SCHDWK", quotaASTLM, ssExQuota, "always"},
	{"SYS$QIO", quotaASTLM, ssExQuota, "with an astadr, or an attention AST enabled"},
	{"SYS$ENQ", quotaASTLM, ssExQuota, "with an astadr (the status is unconfirmed)"},
	{"SYS$GETLKI", quotaASTLM, ssExQuota, "with an astadr"},
	{"SYS$UPDSEC", quotaASTLM, ssExQuota, "with an astadr"},
	{"SYS$BRKTHRU", quotaASTLM, ssExQuota, "with an astadr"},
	{"SYS$GETDVI", quotaASTLM, ssExAstLm, "with an astadr"},
	{"SYS$GETJPI", quotaASTLM, ssExAstLm, "with an astadr (VMS 7.1's answer, testdata/quo212: the manual lists no quota)"},
	{"SYS$GETSYI", quotaASTLM, ssExAstLm, "with an astadr"},
	{"SYS$GETQUI", quotaASTLM, ssExAstLm, "with an astadr"},
	{"SYS$SNDJBC", quotaASTLM, ssExAstLm, "with an astadr"},

	// TQELM, the job's. A timer request and a scheduled wakeup each take
	// a timer queue entry, and so does a temporary common event flag
	// cluster for as long as it exists. VMS 7.1 charged each and
	// returned SS$_EXQUOTA from $SETIMR and $SCHDWK (testdata/quo212);
	// $ASCEFC's status is the manual's.
	{"SYS$SETIMR", quotaTQELM, ssExQuota, "always"},
	{"SYS$SCHDWK", quotaTQELM, ssExQuota, "always"},
	{"SYS$ASCEFC", quotaTQELM, ssExQuota, "when it creates a temporary cluster"},

	// BIOLM and DIOLM. Every $QIO needs one left of the limit of its
	// kind, buffered or direct, and holds it until it completes. With
	// none left the process waits (chargeIO), or, with resource wait
	// mode off, gets the status: VMS 7.1 returned SS$_EXQUOTA for the
	// forty-first read left waiting on a mailbox (testdata/quo212).
	{"SYS$QIO", quotaBIOLM, ssExQuota, "a request to a buffered device, resource wait mode off"},
	{"SYS$QIO", quotaDIOLM, ssExQuota, "a request to a direct device, resource wait mode off"},

	// BYTLM, the job's. A temporary mailbox takes its bytes for as long
	// as it exists, and VMS 7.1 returned SS$_EXBYTLM for the mailbox that
	// the job had no bytes for (testdata/quo212, the case LM). A read or
	// a write of a terminal needs its transfer's bytes, and $BRKTHRU its
	// message's; their statuses are the manual's.
	{"SYS$CREMBX", quotaBYTLM, ssExBytLm, "when it creates a temporary mailbox"},
	{"SYS$QIO", quotaBYTLM, ssExQuota, "a read or a write of a terminal, resource wait mode off"},
	{"SYS$BRKTHRU", quotaBYTLM, ssExQuota, "resource wait mode off"},

	// FILLM, the job's. RMS asks before it accesses a file on a volume
	// or a tape (rms.Context.FileQuota, which is chargeFile), and the
	// status here is the service's FAB$L_STV, under RMS$_ACC in
	// FAB$L_STS: VMS 7.1's answer to the $OPEN past the limit
	// (testdata/quo212, the case LF). A file takes 192 bytes of the
	// byte limit too; the status for a job without them is govax's
	// choice, unconfirmed.
	{"SYS$OPEN", quotaFILLM, ssExQuota, "a file on a volume or a tape: RMS$_ACC, this status in the STV"},
	{"SYS$CREATE", quotaFILLM, ssExQuota, "a file on a volume or a tape: RMS$_ACC, this status in the STV"},
	{"SYS$OPEN", quotaBYTLM, ssExBytLm, "a file's 192 bytes: RMS$_ACC, this status in the STV (unconfirmed)"},
	{"SYS$CREATE", quotaBYTLM, ssExBytLm, "a file's 192 bytes: RMS$_ACC, this status in the STV (unconfirmed)"},
	{"SYS$QIO", quotaFILLM, ssExQuota, "a file accessed on a channel: the IOSB's status (unconfirmed)"},
}

// chargeStatus returns the status that service's check of q returns when
// none is left. A service that the registry lacks gets SS$_EXQUOTA, and
// TestQuotaChargesRegistry fails.
func chargeStatus(service string, q quota) uint32 {
	for _, c := range quotaCharges {
		if c.service == service && c.quota == q {
			return c.status
		}
	}

	return ssExQuota
}

// chargeAST is service's check of the AST limit, made before it queues
// an AST or makes a request that will queue one: 0 if the process has
// one left, else the service's status (the registry's). The AST or the
// request that the service then makes holds the charge (outstandingASTs).
func (env *Environment) chargeAST(service string) uint32 {
	if env.remainingASTs() > 0 {
		return 0
	}

	return chargeStatus(service, quotaASTLM)
}

// chargeTimer is service's check of the job's timer queue entry limit,
// made before it queues a timer request or a wakeup, or creates a
// temporary common event flag cluster: 0 if the job has an entry left,
// else the service's status. What the service then makes holds the
// charge (outstandingTimers).
func (env *Environment) chargeTimer(service string) uint32 {
	if env.remainingTimers() > 0 {
		return 0
	}

	return chargeStatus(service, quotaTQELM)
}

// chargeIO is $QIO's check of the process's I/O limit for req, made
// before the request is given to its driver: BIOLM for a buffered
// device, DIOLM for a direct one. It returns 0 if the process has one
// left. A request that is left pending then holds it until it completes
// (outstandingIO); one that completes inside the call never held any.
//
// With none left, what happens depends on resource wait mode. Enabled
// (the default), the process waits for the resource: chargeIO records
// the wait and returns ioResourceWait, and $QIO's XFC runs again when
// one of the process's requests has completed. VMS 7.1 put a process in
// the state RWAST there (testdata/quo212, the case RW), which govax's
// SHOW SYSTEM shows too. Disabled ($SETRWM, PRC$M_SSRWAIT, or
// IO$M_NORSWAIT on a mailbox request), the status is the registry's,
// SS$_EXQUOTA.
//
// On VMS nothing but a request's completion ends the wait: an AST isn't
// delivered, and the process can't be deleted, which is how the probe's
// subprocess outlived STOP. govax delivers ASTs to the waiting process
// and deletes it when asked, so that Ctrl/Y, $FORCEX, and STOP still
// work on a program that has used up its limit.
//
// A read or a write of a terminal needs its transfer's bytes of the
// job's byte limit as well (ioBytes), which a read holds while it is
// pending. Without them the process waits for the job's quota, or gets
// SS$_EXQUOTA. A transfer larger than the whole limit gets the status
// at once, since no wait could end.
func (env *Environment) chargeIO(req *ioRequest) uint32 {
	q, remaining := quotaBIOLM, env.remainingBufferedIO
	if isDirectIO(req.channel.Device) {
		q, remaining = quotaDIOLM, env.remainingDirectIO
	}

	noWait := env.Process.ResourceWaitDisabled ||
		req.channel.Device.DevClass == iodev.DeviceClassMailbox && req.modified(ioModNoRSWait)

	if remaining() == 0 {
		if noWait {
			return chargeStatus("SYS$QIO", q)
		}

		_ = env.waitOn(sched.StateMWAIT, sched.ResourceAST, resourceBoost, func() bool { return remaining() > 0 })

		return ioResourceWait
	}

	need := ioBytes(req)
	if need == 0 {
		return 0
	}

	st := env.chargeBytes("SYS$QIO", need, noWait)
	if st == 0 {
		req.bytes = need
	}

	return st
}

// ioBytes is how many bytes of the job's byte limit a $QIO request
// needs: a terminal's read or write, the size of its transfer (P2),
// which is the system buffer that VMS's terminal driver allocates for
// it. Nothing else needs any. A mailbox's messages are charged to the
// mailbox's own buffer quota, which the job paid for when it created
// the mailbox: VMS 7.1's counts showed no bytes held by a read or a
// write left waiting on one (testdata/quo212, the case MB). A disk's or
// a tape's transfer is direct I/O, which uses no system buffer.
func ioBytes(req *ioRequest) uint32 {
	if req.channel.Device.DevClass != iodev.DeviceClassTT || !terminalTransferFunctions[req.function] {
		return 0
	}

	return req.p[1]
}

// terminalTransferFunctions are the terminal functions that move data:
// the reads and the writes.
var terminalTransferFunctions = map[uint32]bool{
	ioCode("IO$_READVBLK"):    true,
	ioCode("IO$_READLBLK"):    true,
	ioCode("IO$_READPBLK"):    true,
	ioCode("IO$_TTYREADALL"):  true,
	ioCode("IO$_TTYREADPALL"): true,
	ioCode("IO$_READPROMPT"):  true,
	ioCode("IO$_WRITEVBLK"):   true,
	ioCode("IO$_WRITELBLK"):   true,
	ioCode("IO$_WRITEPBLK"):   true,
}

// chargeBytes is service's check of the job's byte limit for n bytes: 0
// if the job has them left, else what the caller is to return. What the
// service then makes (a mailbox, a pending request) holds the charge
// (bytesOffLimit, outstandingBytes).
//
// A service that never waits for a quota ($CREMBX) passes noWait true,
// and gets its status from the registry. One that does ($QIO, $BRKTHRU)
// passes whether resource wait mode is off for the call. With the mode
// on and n no more than the job's whole limit, chargeBytes records the
// process's wait for the job's quota and returns ioResourceWait: the
// service returns ErrWait and is run again when the bytes are there.
// The state is MWAIT for RSN$_JQUOTA, which SHOW SYSTEM shows as RWQUO
// (unconfirmed: the probe has no case of it).
func (env *Environment) chargeBytes(service string, n uint32, noWait bool) uint32 {
	if n <= env.remainingBytes() {
		return 0
	}

	if noWait || n > env.byteLimit() {
		return chargeStatus(service, quotaBYTLM)
	}

	_ = env.waitOn(sched.StateMWAIT, sched.ResourceJobQuota, resourceBoost, func() bool { return n <= env.remainingBytes() })

	return ioResourceWait
}

// chargeFile is the check made before a file is opened for the process:
// 0 if its job has one left of the open file limit and the bytes that
// an open file takes of the byte limit, else the system status that says
// which is used up. RMS asks through it for $OPEN and $CREATE (and
// reports RMS$_ACC with the status in the STV), DCL for its OPEN
// command, a command procedure, and an /OUTPUT file, the image
// activator for an image's file, and the disk and tape drivers for a
// file accessed on a channel. The open file then holds both charges
// (outstandingFiles, bytesOffLimit).
//
// service names the registry's rows: "SYS$OPEN" for RMS and for DCL, and
// "SYS$QIO" for a file that a program accesses on a channel itself
// (IO$_ACCESS or IO$_CREATE with IO$M_ACCESS), whose status is the
// request's, in the IOSB.
func (env *Environment) chargeFile(service string) uint32 {
	if env.remainingFiles() == 0 {
		return chargeStatus(service, quotaFILLM)
	}

	if env.remainingBytes() < openFileBytes {
		return chargeStatus(service, quotaBYTLM)
	}

	return 0
}

// openFileQuota is chargeFile as RMS asks it (rms.Context.FileQuota).
func (env *Environment) openFileQuota() uint32 { return env.chargeFile("SYS$OPEN") }

// ChargeFile is chargeFile for DCL, which opens a command procedure's
// file and its OPEN command's files for the process (dclshell).
func (env *Environment) ChargeFile() uint32 { return env.openFileQuota() }

// Sizes of the byte limit's charges, from VMS 7.1's counts
// (testdata/quo212).
const (
	// mailboxOverhead is what a temporary mailbox costs beyond its
	// buffer quota, and mailboxChargeUnit the unit that the sum is
	// rounded up to: the probe's mailboxes of 16, 1000, 1056, 2000, and
	// 4000 bytes cost 256, 1216, 1280, 2240, and 4224.
	mailboxOverhead   = 208
	mailboxChargeUnit = 64

	// mailboxReserve is what $CREMBX wants left beyond the mailbox's
	// charge, "overhead in case of process deletion" (VAX/VMS Internals
	// and Data Structures, section 18.5.1).
	mailboxReserve = 256

	// openFileBytes is what each open file costs: its window control
	// block. The probe's $OPEN took 192 bytes and its $CLOSE returned
	// them.
	openFileBytes = 192
)

// mailboxCharge is what a temporary mailbox with the buffer quota bufquo
// takes from its job's byte limit and count.
func mailboxCharge(bufquo uint32) uint32 {
	return (bufquo + mailboxOverhead + mailboxChargeUnit - 1) / mailboxChargeUnit * mailboxChargeUnit
}
