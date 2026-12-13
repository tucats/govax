package dclshell

import (
	"errors"
	"strings"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/dcl"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// RUN (Process) (docs/planning/PHASE-174 - RUN process.md).
//
// RUN with any of RUN (Process)'s qualifiers doesn't run the image in
// the current process: it creates a process to run it, says so, and
// returns at once, as VMS's DCL does by calling $CREPRC:
//
//	$ RUN/PROCESS_NAME=WORKER/OUTPUT=WORKER.LOG WORKER
//	%RUN-S-PROC_ID, identification of created process is 00000110
//
// With /DETACHED or /UIC the process is detached, the master of a job of
// its own, outliving its creator; otherwise it is a subprocess, in the
// creator's job and deleted with it. Either way it has no terminal
// (Decision 9), and its SYS$INPUT, SYS$OUTPUT, and SYS$ERROR are the
// strings /INPUT, /OUTPUT, and /ERROR give, plain logical names that
// nothing opens until a program writes to one (Decision 4).
//
// This is Go calling corevms's CreateProcess, the Go behind $CREPRC, for
// process 1's DCL and every other process's alike: VMS 7.1's RUN was an
// image, RUNDET.EXE, which DCL ran in the creator's process, so the
// process asking is the creator (the phase doc's progress log). The
// qualifiers become $CREPRC's arguments as Decision 3 lists them, and
// the scheduling qualifiers a $SCHDWK for the new process (Decision 7).
//
// Before any process is made, the image is looked for: one that isn't
// there is %RUN-F-PARSEFAIL with RMS's reason, a wildcard PARSEFAIL with
// LIB$_NOWILD (A.7, 5). A refusal of $CREPRC's is %RUN-F-CREPRC with its
// status on the next line, $STATUS RUN$_CREPRC with the message's bit;
// a success leaves $STATUS SS$_NORMAL.

// runProcessQualifiers are RUN (Process)'s qualifiers: RUN with any of
// them creates a process. (/DEBUG, RUN (Image)'s, is taken with them and
// ignored, as VMS 7.1 took it.)
var runProcessQualifiers = []string{
	"ACCOUNTING", "AST_LIMIT", "AUTHORIZE", "BUFFER_LIMIT", "DELAY", "DETACHED", "DUMP",
	"ENQUEUE_LIMIT", "ERROR", "EXTENT", "FILE_LIMIT", "INPUT", "INTERVAL", "IO_BUFFERED",
	"IO_DIRECT", "JOB_TABLE_QUOTA", "MAILBOX", "MAXIMUM_WORKING_SET", "ON", "OUTPUT",
	"PAGE_FILE", "PRIORITY", "PRIVILEGES", "PROCESS_NAME", "QUEUE_LIMIT", "RESOURCE_WAIT",
	"SCHEDULE", "SERVICE_FAILURE", "SUBPROCESS_LIMIT", "SWAPPING", "TIME_LIMIT", "TRUSTED",
	"UIC", "WORKING_SET",
}

// IsRunProcess reports whether r, a RUN command, is RUN (Process): it
// has one of runProcessQualifiers.
func IsRunProcess(r *dcl.Result) bool {
	for _, q := range runProcessQualifiers {
		if r.Present(q) {
			return true
		}
	}

	return false
}

// runQuotaQualifiers are RUN's quota qualifiers and the $CREPRC quota
// list codes they give (Decision 3). /TIME_LIMIT, a delta time, is
// apart (runQuotas).
var runQuotaQualifiers = []struct{ qualifier, code string }{
	{"AST_LIMIT", "PQL$_ASTLM"},
	{"BUFFER_LIMIT", "PQL$_BYTLM"},
	{"ENQUEUE_LIMIT", "PQL$_ENQLM"},
	{"EXTENT", "PQL$_WSEXTENT"},
	{"FILE_LIMIT", "PQL$_FILLM"},
	{"IO_BUFFERED", "PQL$_BIOLM"},
	{"IO_DIRECT", "PQL$_DIOLM"},
	{"JOB_TABLE_QUOTA", "PQL$_JTQUOTA"},
	{"MAXIMUM_WORKING_SET", "PQL$_WSQUOTA"},
	{"PAGE_FILE", "PQL$_PGFLQUOTA"},
	{"QUEUE_LIMIT", "PQL$_TQELM"},
	{"SUBPROCESS_LIMIT", "PQL$_PRCLM"},
	{"WORKING_SET", "PQL$_WSDEFAULT"},
}

// The $CREPRC status flags RUN's qualifiers set.
var (
	prcNOUAF   = vmsdef.Symbols["PRC$M_NOUAF"]
	prcDETACH  = vmsdef.Symbols["PRC$M_DETACH"]
	prcNOACNT  = vmsdef.Symbols["PRC$M_NOACNT"]
	prcIMGDMP  = vmsdef.Symbols["PRC$M_IMGDMP"]
	prcSSRWAIT = vmsdef.Symbols["PRC$M_SSRWAIT"]
	prcSSFEXCU = vmsdef.Symbols["PRC$M_SSFEXCU"]
	prcPSWAPM  = vmsdef.Symbols["PRC$M_PSWAPM"]
	prcTCB     = vmsdef.Symbols["PRC$M_TCB"]
	prcHIBER   = vmsdef.Symbols["PRC$M_HIBER"]
)

// Statuses RUN (Process) shows.
var (
	libNoWild     = vmsdef.Symbols["LIB$_NOWILD"]
	ssNoSuchNode  = vmsdef.Symbols["SS$_NOSUCHNODE"]
	ssNoSuchID    = vmsdef.Symbols["SS$_NOSUCHID"]
	ssIvIdent     = vmsdef.Symbols["SS$_IVIDENT"]
	ssBadParam    = vmsdef.Symbols["SS$_BADPARAM"]
	rmsFileNotFnd = vmsdef.Symbols["RMS$_FNF"]
)

// RunProcess is RUN (Process), r its command (see above).
func (c *Interpreter) RunProcess(r *dcl.Result) error {
	if err := c.machine.RequireInit(); err != nil {
		return err
	}

	env := c.RTL
	if env == nil {
		return vmserrors.New(vmserrors.CLI_NEEDRTL, "RUN")
	}

	// /DETACHED can't be negated, as VMS 7.1's DCL refused /NODETACHED
	// (A.7, 5). The grammar takes it negated, so that the refusal is
	// VMS's NOTNEG, not govax's own grammars' NONEGATE.
	if r.Negated("DETACHED") {
		return vmserrors.NewSegment(vmserrors.CLI_NOTNEG, r.Typed("DETACHED"))
	}

	image := r.String("FILE")

	if status := checkRunImage(env, image); status != 0 {
		return c.runFailure(vmsdef.RunParseFail, []string{image}, status)
	}

	req, status, err := runRequest(env, r)
	if err != nil {
		return err
	}

	if status != 0 {
		return c.runFailure(vmsdef.RunCreprc, nil, status)
	}

	wake, err := c.runWakeup(env, r)
	if err != nil {
		return err
	}

	// /ON names a node to create the process on, and govax is a node in
	// no cluster: every node, its own too, is unknown, as VMS 7.1 with no
	// cluster refused SIMVAX itself (Decision 12).
	if r.Present("ON") {
		return c.runFailure(vmsdef.RunCreprc, nil, ssNoSuchNode)
	}

	child, st := env.CreateProcess(req)
	if st != ssNormal {
		return c.runFailure(vmsdef.RunCreprc, nil, st)
	}

	if wake.scheduled {
		_ = env.ScheduleWakeup(child, wake.expiry, wake.repeat)
	}

	c.Printf("%%RUN-S-PROC_ID, identification of created process is %08X\n", child.Process.PID)
	c.SetCommandStatus(ssNormal, nil)

	return nil
}

// checkRunImage looks for image, the file RUN (Process) names, as the
// new process will find it, from env's default directory with the type
// EXE: 0 if it is there, else the status PARSEFAIL shows under itself:
// LIB$_NOWILD for a wildcard, RMS's reason for a file that can't be
// found (RMS$_FNF, RMS$_DNF, ...).
func checkRunImage(env *corevms.Environment, image string) uint32 {
	if strings.ContainsAny(image, "*%") {
		return libNoWild
	}

	// LOGINOUT is found by its name alone: govax's is Go, with no image
	// on the system volume (corevms.IsLoginout).
	if corevms.IsLoginout(image) {
		return 0
	}

	s := env.Session
	if s == nil {
		return 0
	}

	// A host file (a name while the default directory is the host's) is
	// left for the new process to find, its failure the process's own.
	loc, err := s.Locate(image, false)
	if err == nil && loc.Host {
		return 0
	}

	if err == nil {
		_, err = s.LocateImageFile(s.ImageLocation(loc))
	}

	if err == nil {
		return 0
	}

	var notFound *rms.NotFoundError
	if errors.As(err, &notFound) {
		return rmsFileNotFnd
	}

	return s.Condition(err, "", "", false).Status
}

// runFailure shows RUN (Process)'s failure: the message code (with its
// $FAO arguments), then the reason, status, on the line under it; and
// makes the command's status code with the message's bit, as VMS 7.1's
// $STATUS had it after CREPRC (A.7, 5).
func (c *Interpreter) runFailure(code uint32, args []string, status uint32) error {
	text := vmsdef.FormatMessage(code, toAny(args)...)
	c.Printf("%%%s\n", text)
	c.Printf("%s\n", rms.FileCondition{Status: status}.Lines())

	code |= stsInhibitMsg
	c.SetCommandStatus(code, nil)

	return c.statusFailure(code)
}

// toAny is args as $FAO's arguments.
func toAny(args []string) []any {
	out := make([]any, len(args))
	for i, a := range args {
		out[i] = a
	}

	return out
}

// runRequest is the CreateRequest RUN (Process)'s qualifiers in r ask
// env to make (Decision 3); or a status RUN shows as CREPRC's reason for
// a value $CREPRC's arguments can't carry (a UIC the rights database
// doesn't name), or DCL's error for a privilege that isn't one
// (CLI$_IVKEYW, as SET PROCESS/PRIVILEGES gives it).
func runRequest(env *corevms.Environment, r *dcl.Result) (corevms.CreateRequest, uint32, error) {
	p := env.Process

	req := corevms.CreateRequest{
		Image:  r.String("FILE"),
		Input:  r.String("INPUT"),
		Output: r.String("OUTPUT"),
		Error:  r.String("ERROR"),
		Name:   r.String("PROCESS_NAME"),

		// DCL's defaults: the creator's base priority and current
		// privileges (Decision 2).
		BasePriority:  p.BasePriority,
		Privileges:    p.CurrentPrivileges,
		HasPrivileges: true,

		NoTerminal:     true,
		LogicalStreams: true,
	}

	if r.Present("PRIORITY") {
		v := r.Int("PRIORITY")
		if v < 0 || v > 0xFFFFFFFF {
			return req, ssBadParam, nil
		}

		req.BasePriority = uint32(v)
	}

	if r.Present("PRIVILEGES") {
		mask, err := runPrivileges(p.CurrentPrivileges, r.List("PRIVILEGES"))
		if err != nil {
			return req, 0, err
		}

		req.Privileges = mask
	}

	if r.Present("UIC") {
		uic, status := runUIC(env, r.String("UIC"))
		if status != 0 {
			return req, status, nil
		}

		req.UIC = uic
	}

	if r.Present("MAILBOX") {
		req.TerminationMailbox = uint32(r.Int("MAILBOX")) & 0xFFFF
	}

	req.Quotas = runQuotas(env, r)
	req.Flags = runFlags(r)

	// LOGINOUT's process (Decision 5, A.7, 6): /AUTHORIZE logs it in from
	// the authorization file, and /ERROR is ignored, its SYS$ERROR its
	// output, as VMS 7.1's L04 made no L04.ERR.
	if corevms.IsLoginout(req.Image) {
		req.Authorize = r.Present("AUTHORIZE") && !r.Negated("AUTHORIZE")
		req.Error = req.Output
	}

	return req, 0, nil
}

// runFlags are the $CREPRC status flags r's qualifiers ask for.
// PRC$M_NOUAF is set unless /AUTHORIZE is given, as VMS 7.1's RUN set it
// for every image (A.7, 2: flags %X40 for a subprocess, %X240 detached).
func runFlags(r *dcl.Result) uint32 {
	var flags uint32

	set := func(on bool, flag uint32) {
		if on {
			flags |= flag
		}
	}

	negated := func(q string) bool { return r.Present(q) && r.Negated(q) }
	given := func(q string) bool { return r.Present(q) && !r.Negated(q) }

	set(!given("AUTHORIZE"), prcNOUAF)
	set(r.Present("DETACHED"), prcDETACH)
	set(negated("ACCOUNTING"), prcNOACNT)
	set(given("DUMP"), prcIMGDMP)
	set(negated("RESOURCE_WAIT"), prcSSRWAIT)
	set(given("SERVICE_FAILURE"), prcSSFEXCU)
	set(negated("SWAPPING"), prcPSWAPM)
	set(given("TRUSTED"), prcTCB)
	set(r.Present("DELAY") || r.Present("SCHEDULE") || r.Present("INTERVAL"), prcHIBER)

	return flags
}

// runPrivileges is /PRIVILEGES's mask (Decision 3): the creator's
// current privileges, current, unless NOSAME is named (none), with each
// named privilege added and each NO-name taken out; ALL and NOALL are
// every privilege. SAME names the creator's set. $CREPRC then holds the
// mask to the creator's own unless it has SETPRV.
func runPrivileges(current uint64, items []string) (uint64, error) {
	mask := current

	for _, item := range items {
		for _, key := range strings.Split(strings.Trim(item, "()"), ",") {
			key = strings.ToUpper(strings.TrimSpace(key))

			switch key {
			case "":
				continue
			case "SAME":
				mask |= current

				continue
			case "NOSAME":
				mask = 0

				continue
			case "ALL":
				mask = corevms.AllPrivileges

				continue
			case "NOALL":
				mask = 0

				continue
			}

			if bit, ok := corevms.PrivilegeMask(key); ok {
				mask |= bit

				continue
			}

			rest, negated := strings.CutPrefix(key, "NO")
			bit, ok := corevms.PrivilegeMask(rest)

			if !negated || !ok {
				return 0, vmserrors.NewSegment(vmserrors.CLI_IVKEYW, key)
			}

			mask &^= bit
		}
	}

	return mask, nil
}

// runUIC is /UIC's value as a UIC: "[g,m]", or a name the rights
// database has ("TESTER", "[TESTER]"); or the status a UIC that names no
// identifier gives (SS$_NOSUCHID), or one that can't be read
// (SS$_IVIDENT). Which message VMS shows for either is unconfirmed:
// govax shows it under CREPRC.
func runUIC(env *corevms.Environment, text string) (uint32, uint32) {
	lookup := func(name string) (uint32, bool) {
		v, status := env.IdentifierValue(name)

		return v, status == 0
	}

	uic, err := security.ParseUIC(text, lookup)
	if err != nil {
		var missing security.ErrNoSuchIdentifier
		if errors.As(err, &missing) {
			return 0, ssNoSuchID
		}

		return 0, ssIvIdent
	}

	return uint32(uic), 0
}

// runQuotas is the $CREPRC quota list r's quota qualifiers give, in
// runQuotaQualifiers' order, with /TIME_LIMIT's CPU time (a delta, in
// 10-millisecond ticks) last.
func runQuotas(env *corevms.Environment, r *dcl.Result) []corevms.QuotaItem {
	var items []corevms.QuotaItem

	for _, q := range runQuotaQualifiers {
		if r.Present(q.qualifier) {
			items = append(items, corevms.QuotaItem{Code: vmsdef.Symbols[q.code], Value: uint32(r.Int(q.qualifier))})
		}
	}

	if r.Present("TIME_LIMIT") {
		if t, ok := env.ParseTime(r.String("TIME_LIMIT")); ok {
			ticks := uint64(-int64(t)) / (vmsdef.TicksPerSecond / 100)
			items = append(items, corevms.QuotaItem{Code: vmsdef.Symbols["PQL$_CPULM"], Value: uint32(ticks)})
		}
	}

	return items
}

// runWake is the wakeup RUN schedules for its new process (Decision 7):
// when, as a VMS time, and how often after that (0: once).
type runWake struct {
	scheduled      bool
	expiry, repeat uint64
}

// runWakeup reads /DELAY, /SCHEDULE, and /INTERVAL: the first wakeup at
// /DELAY's delta or /SCHEDULE's time, or now for /INTERVAL alone, and
// then every /INTERVAL. The grammar has checked each delta's form, so
// one $BINTIM can't read is CLI$_IVDTIME all the same; /SCHEDULE's time
// is read here.
// /INTERVAL=0 is one wakeup (VMS 7.1 called the image once, H08B).
func (c *Interpreter) runWakeup(env *corevms.Environment, r *dcl.Result) (runWake, error) {
	var w runWake

	delta := func(q string) (uint64, error) {
		t, ok := env.ParseTime(r.String(q))
		if !ok {
			return 0, vmserrors.NewSegment(vmserrors.CLI_IVDTIME, r.String(q))
		}

		return uint64(-int64(t)), nil
	}

	now := env.Clock()

	switch {
	case r.Present("DELAY"):
		d, err := delta("DELAY")
		if err != nil {
			return w, err
		}

		w.scheduled, w.expiry = true, now+d
	case r.Present("SCHEDULE"):
		// An absolute time, or TODAY, TOMORROW, and the like, read as DCL
		// reads one; a combination time is a value missing, as VMS 7.1's
		// DCL took the "+" of /SCHEDULE=+0:00:06 to end it (A.7, 7).
		text := strings.TrimSpace(r.String("SCHEDULE"))
		if text == "" || strings.HasPrefix(text, "+") {
			return w, vmserrors.NewSegment(vmserrors.CLI_VALREQ, "")
		}

		t, ok := c.ParseTime(text)
		if !ok {
			return w, vmserrors.NewSegment(vmserrors.CLI_IVATIME, strings.ToUpper(text))
		}

		w.scheduled, w.expiry = true, t
	case r.Present("INTERVAL"):
		w.scheduled, w.expiry = true, now
	}

	if r.Present("INTERVAL") {
		d, err := delta("INTERVAL")
		if err != nil {
			return w, err
		}

		w.repeat = d
	}

	return w, nil
}

// cancelCommand is CANCEL: $CANWAK of the process named, by name (in the
// caller's UIC group, as STOP looks one up) or by /IDENTIFICATION's
// hexadecimal PID, or of the current process with neither
// (docs/planning/PHASE-174 - RUN process.md, Decision 8). Every wakeup
// scheduled for it is removed, a process hibernating stays so, and a
// success says nothing, as VMS 7.1's CANCEL did even for a process with
// no wakeups (A.7, 8). A name that isn't the caller's group's is
// %SYSTEM-W-NONEXPR, a process the caller may not affect
// %SYSTEM-F-NOPRIV, and a node:: name NONEXPR for any node, govax's own
// too, as on VMS 7.1 with no cluster.
func (c *Interpreter) cancelCommand(r *dcl.Result) error {
	if err := c.machine.RequireInit(); err != nil {
		return err
	}

	name, pid := r.String("PROCESS_NAME"), r.String("IDENTIFICATION")

	target := c.RTL

	switch {
	case pid == "" && strings.Contains(name, "::"):
		return vmserrors.New(vmserrors.SS_NONEXPR)
	case name != "" || pid != "":
		env, err := c.stopTarget(name, pid)
		if err != nil {
			return err
		}

		target = env
	}

	if st := c.RTL.CancelWakeups(target); st != ssNormal {
		return vmserrors.New(st)
	}

	c.SetCommandStatus(ssNormal, nil)

	return nil
}
