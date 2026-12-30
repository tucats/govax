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
)

// String returns the quota's name as the authorization file has it.
func (q quota) String() string {
	return [...]string{quotaASTLM: "ASTLM", quotaTQELM: "TQELM", quotaBIOLM: "BIOLM", quotaDIOLM: "DIOLM"}[q]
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
func (env *Environment) chargeIO(req *ioRequest) uint32 {
	q, remaining := quotaBIOLM, env.remainingBufferedIO
	if isDirectIO(req.channel.Device) {
		q, remaining = quotaDIOLM, env.remainingDirectIO
	}

	if remaining() > 0 {
		return 0
	}

	noWait := req.channel.Device.DevClass == iodev.DeviceClassMailbox && req.modified(ioModNoRSWait)
	if env.Process.ResourceWaitDisabled || noWait {
		return chargeStatus("SYS$QIO", q)
	}

	_ = env.waitOn(sched.StateMWAIT, sched.ResourceAST, resourceBoost, func() bool { return remaining() > 0 })

	return ioResourceWait
}
