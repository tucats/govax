package corevms

import (
	"fmt"
	"strings"

	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// Interactive logins (docs/planning/PHASE-144 - interactive processes.md,
// Decisions 1, 2, and 10).
//
// On VMS, a user who presses Return at an idle terminal gets a process:
// the terminal driver asks the job controller for one, and the job
// controller creates a detached process on the terminal running
// LOGINOUT.EXE, with PRC$M_INTER. LOGINOUT asks for the username and
// password, logs the process in to the account, names it, and starts
// DCL, which reads its commands from the terminal until the user logs
// out (*VAX/VMS Internals and Data Structures*, section 23.2).
//
// govax's job controller is Go code in process 1 (batch.go), and so is
// this. A front end that has a terminal line and a Login (BeginLogin's,
// the username and password having been checked) calls StartInteractive,
// which:
//
//   - checks the limits (checkLimits): the interactive limit, then the
//     account's MAXJOBS and MAXACCTJOBS;
//   - takes a terminal unit: the lowest of the System's units (TTA0 to
//     TTA7, then TTB0, eight to a controller, as many as
//     vax.multiuser.maxusers, SetTerminalUnits) that has no Terminal and
//     isn't the console's; or, for a line that names a controller of its
//     own (controllerLine: a browser's, TTW), the lowest free unit of
//     that controller's (SetWebUnits); with none free, the login is
//     refused with LOGIN-F-EXQUOTA, as for too many users;
//   - makes the unit's Terminal on the line, and gives its device record
//     a driven terminal's characteristics, the line's size;
//   - creates the process from the job controller, detached, on the
//     Terminal, which its job then owns, with SYS$INPUT, SYS$OUTPUT, and
//     SYS$ERROR the terminal, the account's UIC, and PRC$M_INTER
//     (startLogin, which batch jobs share);
//   - logs it in, and names it: the username, unless a process in the
//     account's UIC group has that name already, and then the terminal's
//     name, "_TTA1:" (the Internals book, 23.2.1, step 10);
//   - gives it DCL as LOGINOUT's CLI (CLIStartup.Interactive), which
//     writes the welcome and the last logins, sets the home, runs the
//     login procedures, and reads commands from the terminal (internal/
//     dclshell's dclsession.go).
//
// The units' device records are made when the units are, so that SHOW
// DEVICE and $GETDVI list every unit from the start, as VMS lists every
// line of its terminal controllers. An idle unit's record is what VMS
// 7.1 showed of an idle DZ line (testdata/usr144's case D04): online, no
// owner, device type 0 (unknown), an 80-column buffer, and its DEVCHAR,
// DEVDEPEND, and DEVDEPEND2. Single-user govax makes no units: its
// console is its only terminal.
//
// # The interactive limit
//
// The interactive limit (IJOBLIM) is apart from the units
// (docs/planning/PHASE-150 - operators and users.md, Decision 9). It
// counts every interactive job, the console's login among them, as VMS
// counts it (testdata/usr144: 1 with SYSTEM alone at the console), so it
// is one more than the units, maxusers + 1, until SET LOGINS/INTERACTIVE
// sets it, to 0 or more. At the limit a login is refused with
// LOGIN-F-EXQUOTA, and with LOGIN-F-LOGDISABL when the limit is 0,
// unless the account has OPER among its authorized privileges (the DCL
// Dictionary's SET LOGINS; unconfirmed whether VMS looks at the
// authorized or the default privileges). A login can still find every
// unit taken.

// prcINTER is PRC$M_INTER, the flag the job controller creates an
// interactive login's process with (CREPRC_FLAGS %X400, VMS 7.1's,
// testdata/usr144).
var prcINTER = vmsdef.Symbols["PRC$M_INTER"]

// defaultMaxUsers is the number of terminal units until SetTerminalUnits
// makes them, which the interactive limit's default counts: the author's
// choice for govax's vax.multiuser.maxusers (VMS's IJOBLIM defaults to
// 64).
const defaultMaxUsers = 8

// unitsPerController is how many units each terminal controller has, as
// a DZ11 has eight lines: TTA0 to TTA7, then TTB0.
const unitsPerController = 8

// maxTerminalUnits is the most units SetTerminalUnits makes: 22
// controllers of 8, TTA to TTV, so that a controller letter is always a
// letter and W stays the web's (docs/planning/PHASE-179 - web terminal
// plan and server.md, Decision 6).
const maxTerminalUnits = 22 * unitsPerController

// WebController is the controller of a browser's terminals (Decision 6):
// its units are TTW0, TTW1, ..., numbered past 7, as VMS numbers its
// network pseudo-terminals, rather than eight to a controller.
const WebController = "TTW"

// An idle unit's device record (testdata/usr144's case D04).
const (
	idleUnitDevChar    = 0x0C040007
	idleUnitDevDepend  = 0x180012A0
	idleUnitDevDepend2 = 0x00001002
	idleUnitBufSize    = 80
	idleUnitOwnUIC     = 1<<16 | 4 // [1,4], SYSTEM's
)

// loginTable is the System's interactive limit and terminal units.
type loginTable struct {
	// limit is the interactive limit SET LOGINS gave, when limitSet.
	limit    int
	limitSet bool

	// units are the terminal units, in order ("TTA0", "TTA1", ...).
	units []string

	// webUnits are the browsers' units, in order ("TTW0", "TTW1", ...).
	webUnits []string
}

// InteractiveLimit is the most interactive jobs the System takes at
// once, the console's counted: F$GETSYI("IJOBLIM"). Until SET LOGINS sets
// it, it is one more than the terminal units (defaultMaxUsers' before
// they are made).
func (sys *System) InteractiveLimit() int {
	switch {
	case sys.logins.limitSet:
		return sys.logins.limit
	case len(sys.logins.units) > 0:
		return len(sys.logins.units) + 1
	}

	return defaultMaxUsers + 1
}

// SetInteractiveLimit is SET LOGINS/INTERACTIVE=n's change: the limit
// becomes n, 0 or more, the units as they are.
func (sys *System) SetInteractiveLimit(n int) {
	sys.logins.limit, sys.logins.limitSet = max(n, 0), true
}

// SetLogins is SET LOGINS: with set, the interactive limit becomes n,
// which needs OPER (SS$_NOOPER, as a vmserrors condition, nothing
// changed). It returns the limit as it now is and the interactive jobs
// counted against it, which SET LOGINS shows.
func (env *Environment) SetLogins(n int, set bool) (limit, current int, err error) {
	sys := env.System

	if set {
		if st := env.CommandPrivilege("SET LOGINS"); st != 0 {
			return 0, 0, sys.statusError(env, st)
		}

		sys.SetInteractiveLimit(n)
	}

	return sys.InteractiveLimit(), sys.InteractiveCount(), nil
}

// SetTerminalUnits makes the terminal units for n users, at least 1
// (vax.multiuser.maxusers): n of them, each with an idle unit's device
// record (see this file's opening comment), the console's device left as
// it is. Units already made are kept, a lower number leaving them in
// place.
func (sys *System) SetTerminalUnits(n int) {
	n = min(max(n, 1), maxTerminalUnits)

	for i := len(sys.logins.units); i < n; i++ {
		unit := fmt.Sprintf("TT%c%d", 'A'+i/unitsPerController, i%unitsPerController)
		sys.logins.units = append(sys.logins.units, unit)

		if unit != sys.ConsoleDevice() {
			sys.idleUnit(unit)
		}
	}
}

// SetWebUnits makes the browsers' units, n of them (TTW0 to TTWn-1),
// each with an idle unit's device record, for a system with a web
// listener. Units already made are kept. The interactive limit isn't
// changed: it counts the users of both kinds together (Decision 6).
func (sys *System) SetWebUnits(n int) {
	for i := len(sys.logins.webUnits); i < n; i++ {
		unit := fmt.Sprintf("%s%d", WebController, i)
		sys.logins.webUnits = append(sys.logins.webUnits, unit)
		sys.idleUnit(unit)
	}
}

// WebUnits are the browsers' units, in order.
func (sys *System) WebUnits() []string { return append([]string(nil), sys.logins.webUnits...) }

// InteractiveCount is how many interactive jobs are logged in, the
// console's among them: the masters created as interactive logins, and,
// in a system whose process 1 isn't a multiuser job controller, process
// 1, single-user govax's console login. SET LOGINS's "current
// interactive value".
func (sys *System) InteractiveCount() int {
	n := 0

	for _, env := range sys.procs.slots {
		if env == nil || env.Deleted {
			continue
		}

		p := env.Process
		if p.Owner != 0 || p.Job == nil || p.Job.MasterPID != p.PID {
			continue // not a job's master
		}

		if p.CreateFlags&prcINTER != 0 || env == sys.jobController() && !env.IsJobController() {
			n++
		}
	}

	return n
}

// Units are the System's terminal units, in order.
func (sys *System) Units() []string { return append([]string(nil), sys.logins.units...) }

// idleUnit gives unit's device record an idle unit's values, making it if
// the table hasn't one. Its characteristics are its permanent set, where
// that has been changed (termchars.go), and otherwise an idle unit's,
// which become its permanent set.
func (sys *System) idleUnit(unit string) {
	if sys.Devices == nil {
		return
	}

	d := sys.Devices.Redefine(unit, iodev.DeviceOptions{
		DevClass: iodev.DeviceClassTT, DevBufSize: idleUnitBufSize, DevChar: idleUnitDevChar,
		DevDepend: idleUnitDevDepend, DevDepend2: idleUnitDevDepend2, OwnUIC: idleUnitOwnUIC,
	})
	d.PID = 0

	if d.Permanent.Changed {
		restorePermanent(d)
	} else {
		d.Permanent = iodev.TerminalChars{}
		keepPermanent(d)
	}
}

// freeUnit is the lowest unit of controller ("" for the units
// SetTerminalUnits makes) with no Terminal that isn't the console's.
func (sys *System) freeUnit(controller string) (string, bool) {
	units := sys.logins.units

	switch controller {
	case "":
	case WebController:
		units = sys.logins.webUnits
	default:
		return "", false
	}

	for _, unit := range units {
		if unit == sys.ConsoleDevice() {
			continue
		}

		if _, taken := sys.terminals[unit]; !taken {
			return unit, true
		}
	}

	return "", false
}

// The logins StartInteractive refuses, with System Messages' texts.
var (
	errTooManyUsers = loginError("EXQUOTA", "maximum number of users exceeded - try again later")
	errLoginsOff    = loginsOff()
	errUserJobs     = loginError("USEREXC", "you are at maximum allowed processes for your user name")
	errAccountJobs  = loginError("ACNTEXC", "you are at maximum allowed processes for your account name")
	errNoUnit       = errTooManyUsers
)

// loginsOff is LOGIN-F-LOGDISABL, the interactive limit at 0, with what
// VMS 7.1 told the terminal: not the message but "Logins are currently
// disabled; try again later", after which the dialog ended
// (docs/planning/PHASE-185 - console logins.md, D.15, opa185's I01).
func loginsOff() *LoginError {
	e := loginError("LOGDISABL", "logins are currently disabled - try again later")
	e.Says = "Logins are currently disabled; try again later"

	return e
}

// CheckLoginLimits is checkLimits for a login at the console's dialog,
// which is held to the limits as any terminal's is (D.15); the login at
// boot looks at none.
func (sys *System) CheckLoginLimits(l *Login) error { return sys.checkLimits(l) }

// checkLimits is StartInteractive's look at the limits, in order
// (docs/planning/PHASE-144 - interactive processes.md, Decision 6;
// PHASE-150, Decision 9):
//
//   - the interactive limit: the interactive jobs now, the console's
//     counted (InteractiveCount), at InteractiveLimit, is LOGIN-F-EXQUOTA,
//     or LOGIN-F-LOGDISABL when the limit is 0; an account with OPER
//     among its authorized privileges is let past it;
//   - the account's MAXJOBS, if not 0: its username's jobs (interactive,
//     batch, and detached masters, process 1's among them) at it, is
//     LOGIN-F-USEREXC;
//   - its MAXACCTJOBS, if not 0: the same across the jobs of every user
//     with its account name, is LOGIN-F-ACNTEXC.
//
// What MAXJOBS and MAXACCTJOBS count is the AUTHORIZE description's,
// unconfirmed by a run. It returns nil, or the refusal.
func (sys *System) checkLimits(l *Login) error {
	r := l.Record

	if limit := sys.InteractiveLimit(); sys.InteractiveCount() >= limit && uint64(r.Privileges)&privilegeBit("OPER") == 0 {
		if limit == 0 {
			return errLoginsOff
		}

		return errTooManyUsers
	}

	userJobs, accountJobs := 0, 0

	for _, env := range sys.procs.slots {
		if env == nil {
			continue
		}

		p := env.Process
		if p.Owner != 0 || p.Job == nil || p.Job.MasterPID != p.PID {
			continue // not a job's master
		}

		if p.Username == r.Username {
			userJobs++
		}

		if p.Account == r.Account {
			accountJobs++
		}
	}

	switch q := r.Quotas; {
	case q.MAXJOBS != 0 && userJobs >= int(q.MAXJOBS):
		return errUserJobs
	case q.MAXACCTJOBS != 0 && accountJobs >= int(q.MAXACCTJOBS):
		return errAccountJobs
	}

	return nil
}

// StartInteractive logs l in at a terminal on line (see this file's
// opening comment), as a login of class, JobLocal or JobRemote: its
// rights are INTERACTIVE and LOCAL or REMOTE, and its job's mode and
// type follow (Decision 9). It returns the new process, or the refusal: a
// LoginError, or $CREPRC's status as a vmserrors.VMSError (SS$_NOSLOT
// for a process table or S0 pool that is full). A refused login makes
// nothing; the caller tells the line and hangs it up.
func (sys *System) StartInteractive(line Line, l *Login, class JobClass) (*Environment, error) {
	if sys.jobController() == nil {
		return nil, errNoJobController
	}

	// A remote login the system's rules refuse (remoteprivilege.go). The
	// listeners refuse it before this, at the password; this holds
	// whatever starts a session.
	if class == JobRemote {
		if refusal := sys.remoteLoginRefusal(l.Record); refusal != nil {
			return nil, refusal
		}
	}

	if err := sys.checkLimits(l); err != nil {
		return nil, err
	}

	controller := ""
	if c, ok := line.(controllerLine); ok {
		controller = c.Controller()
	}

	unit, ok := sys.freeUnit(controller)
	if !ok {
		return nil, errNoUnit
	}

	r := l.Record

	return sys.startSession(line, l, class, unit, &InteractiveLogin{LGICMD: r.LGICMD, Device: r.Device, Directory: r.Directory})
}

// StartConsoleSession logs l in at the console's device (OPA0:) on line:
// a multiuser system's operator's session (docs/planning/PHASE-145 - the
// system loop.md, Decision 4), started at boot once process 1 has become
// the job controller and given the console terminal up, or a login at
// the console's dialog. It is StartInteractive but for three things: the
// device is the console's, not a unit; the login is local; and no limit
// is looked at here, since the operator at boot logs in first (govax's
// own): a dialog's login asks CheckLoginLimits first (docs/planning/
// PHASE-185 - console logins.md, D.15). home, when not nil, is the session's
// home and login procedure in place of the account's: SYSTEM's, which the
// console chooses as single-user govax's process 1 has it (a home with no
// device or directory leaves the default directory as it is).
func (sys *System) StartConsoleSession(line Line, l *Login, home *InteractiveLogin) (*Environment, error) {
	if sys.jobController() == nil {
		return nil, errNoJobController
	}

	console := sys.ConsoleDevice()
	if _, taken := sys.terminals[console]; taken {
		return nil, fmt.Errorf("the console, %s:, has a terminal already", console)
	}

	if home == nil {
		r := l.Record
		home = &InteractiveLogin{LGICMD: r.LGICMD, Device: r.Device, Directory: r.Directory}
	}

	return sys.startSession(line, l, JobLocal, console, home)
}

// errNoJobController is a login with no job controller to create its
// process: a System whose process 1 is gone.
var errNoJobController = vmserrors.ConditionError{Status: ssNoSlot, Text: "SYSTEM-F-NOSLOT, no PCB available"}

// startSession is StartInteractive's and StartConsoleSession's common
// part: the Terminal made for device on line, its device record given a
// driven terminal's characteristics and the line's size, the process
// created and logged in, and DCL given it as its CLI, with home its
// SYS$LOGIN and login procedure.
func (sys *System) startSession(line Line, l *Login, class JobClass, unit string, home *InteractiveLogin) (*Environment, error) {
	jc := sys.jobController()

	t := NewTerminalOn(unit, line)
	sys.AddTerminal(t)

	// The unit takes the line's characteristics, or its changed
	// permanent ones (termchars.go).
	if rec := t.record(); rec != nil {
		columns, rows := t.lineSize()
		loginChars(rec, columns, rows)
		rec.DevChar = drivenDevChar

		// A line whose far end has no terminal (an SSH session with no
		// pty, a script's) isn't echoed.
		if e, ok := line.(echoLine); ok && !e.Echo() {
			rec.DevDepend |= ttNoEcho
		}

		t.refreshChars()
	}

	device := "_" + unit + ":"

	name := l.Record.Username
	if _, taken := sys.FindProcessName(uint32(l.Record.UIC)>>16, name); taken {
		name = device
	}

	// The login's class decides its rights (LogIn) and its job's mode.
	login := *l
	login.Interactive, login.Remote = true, class == JobRemote
	l = &login

	child, st := jc.startLogin(CreateRequest{
		Image: "LOGINOUT", Input: device, Output: device, Error: device,
		Name: name, UIC: uint32(l.Record.UIC), Flags: prcINTER,
		terminal: t,
	}, l)
	if st != ssNormal {
		sys.removeTerminal(t)

		return nil, sys.statusError(jc, st)
	}

	// The unit is the session's for as long as it lasts: its owner is the
	// process and its UIC, the console's as well as a unit's, as VMS shows
	// a terminal's owner (the author's VMS system, 2026-12-06).
	if rec := t.record(); rec != nil {
		rec.PID = child.Process.PID
		rec.OwnUIC = child.Process.UIC
		t.loginProfile(rec, child.Process.UIC)
	}

	child.session = t
	child.Process.Job.Class = class
	child.Process.Job.remote = class == JobRemote
	child.Startup.CLI = &CLIStartup{Login: true, Interactive: home}

	if h, ok := line.(TerminalHolder); ok {
		h.HoldTerminal(t)
	}

	return child, nil
}

// A TerminalHolder is a Line that is told the Terminal its session is
// made on: a test harness's, which asks the Terminal, from its own
// goroutine, whether the session reads (ReadArmed, OutputDrained), as a
// ScriptTerminal does. HoldTerminal is called on the machine's goroutine,
// once, as the session starts.
type TerminalHolder interface {
	HoldTerminal(t *Terminal)
}

// startLogin is the job controller's part of starting a login, an
// interactive one's or a batch job's: req's process created, by the job
// controller, which may give it anything, then logged in to l's account,
// with req's name and flags. It returns the process and SS$_NORMAL, or
// nil and $CREPRC's status.
func (env *Environment) startLogin(req CreateRequest, l *Login) (*Environment, uint32) {
	req.jobController = true

	child, st := env.CreateProcess(req)
	if st != ssNormal {
		return nil, st
	}

	child.LogIn(l)

	// The account's priority is the process's base priority, the
	// scheduler's too: $CREPRC put the process there at the base it was
	// asked for, which a login's request leaves out (0). A batch job's is
	// then its queue's.
	if err := env.sched.SetBasePriority(handle(child), int(child.Process.BasePriority)); err == nil {
		env.requestReschedule()
	}

	p := child.Process
	p.Name = req.Name
	p.CreateFlags = req.Flags

	return child, ssNormal
}

// completeInteractive is the job controller's part of an interactive
// login's master's deletion, however it ends (its LOGOUT, a STOP, a
// hang-up; docs/planning/PHASE-144 - interactive processes.md, Decision
// 12): the terminal leaves the System's table, its unit is idle again,
// free for the next login at once, and the line hangs up once what the
// session wrote (LOGOUT's report) has gone out, so the connection
// closes. VMS keeps a dial-up line unavailable for 2 seconds after a
// logout; govax doesn't. The console's line, in a system whose console
// is a terminal like the others, is given back to the console's login
// dialog instead (consoleline.go).
func (sys *System) completeInteractive(env *Environment) {
	t := env.session
	if t == nil {
		return
	}

	release := sys.returnsLine(t)

	env.session = nil
	sys.removeTerminal(t)
	sys.endOperator(t)

	if t.drv != nil {
		t.drv.closeLine(release)

		return
	}

	t.HangUp()
}

// consoleSession reports whether env is the operator's session, on the
// console's device (StartConsoleSession).
func (sys *System) consoleSession(env *Environment) bool {
	return env.session != nil && env.session.device == sys.ConsoleDevice()
}

// removeTerminal takes t out of the System's table, and gives its unit's
// record an idle unit's values again. The console's record, STARTUP.COM's,
// keeps its values but its characteristics, which return to its permanent
// set (termchars.go), and loses its owner: no process, and SYSTEM's UIC
// again.
func (sys *System) removeTerminal(t *Terminal) {
	if sys.terminals[t.device] != t {
		return
	}

	delete(sys.terminals, t.device)

	if t.device != sys.ConsoleDevice() {
		sys.idleUnit(t.device)
		t.logoutProfile()

		return
	}

	if rec := t.record(); rec != nil {
		rec.PID = 0
		rec.OwnUIC = idleUnitOwnUIC
		restorePermanent(rec)
		t.logoutProfile()
	}
}

// statusError is st as an error whose text is its message, as env shows
// it, without the leading "%" ("SYSTEM-F-NOSLOT, no PCB available").
func (sys *System) statusError(env *Environment, st uint32) error {
	return vmserrors.ConditionError{Status: st, Text: strings.TrimPrefix(env.StatusText(st), "%")}
}
