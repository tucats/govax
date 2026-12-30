package corevms

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/tucats/govax/internal/security"
	"github.com/tucats/govax/internal/uaf"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// Logging in (docs/planning/PHASE-95 - authentication.md, Decision 7).
//
// On VMS, LOGINOUT turns a new process into a user's: it reads the
// user's SYSUAF.DAT record, refuses a disabled account, and gives the
// process the record's username, account, UIC, privileges, priority, and
// quotas, and the identifiers the user holds with the environmental ones
// (INTERACTIVE and LOCAL at a terminal). It notes the login's time in the
// record, and tells the user when the last one was.
//
// govax does the same in two steps. BeginLogin is LOGINOUT's look at the
// authorization file: it checks the account, notes the time, and returns
// a Login holding what the process is to get. LogIn gives a process a
// Login. They're apart because process 1 is made again at each VMINIT
// (a new System), and must be the same user again without a second login
// being recorded: the machine keeps the Login and gives it to each new
// process 1. DCL's side (SYS$LOGIN and its kin, the default directory)
// is dclshell's.

// LoginError is a login LOGINOUT refuses: its LGI$_ condition and the
// message's identifier and text ("%LOGIN-F-DISUSER, account is
// disabled", VMS 7.1's, the probe's round 2).
type LoginError struct {
	Status      uint32
	Ident, Text string

	// Says is what a user logging in at a terminal is told, when VMS
	// tells them something other than the message: "Your account has
	// expired; contact your system manager" (docs/planning/PHASE-153 -
	// password expiration.md, the probe's C01); "" for the message.
	Says string
}

func (e *LoginError) Error() string { return "LOGIN-F-" + e.Ident + ", " + e.Text }

// Shown is the line a terminal shows for the refusal: Says, or the
// message ("%LOGIN-F-DISUSER, account is disabled").
func (e *LoginError) Shown() string {
	if e.Says != "" {
		return e.Says
	}

	return "%" + e.Error()
}

// The logins LOGINOUT refuses. DISUSER's text is VMS 7.1's; NOSUCHUSER's
// and CLIFAIL's are unconfirmed (a terminal login with a bad username
// says only "User authorization failure", and the probe tried no other
// CLI).
func loginError(ident, text string) *LoginError {
	return &LoginError{Status: vmsdef.LibrarySymbols["LGI$_"+ident], Ident: ident, Text: text}
}

// LoginRecord returns the account username may log in as from f at now:
// its record, or a LoginError for an account f doesn't have, one with
// DISUSER, one whose CLI isn't DCL, the only one govax has, one that has
// expired (AUTHORIZE's /EXPIRATION), or one with the PWD_EXPIRED flag,
// whose user let an expired password's last warning pass
// (docs/planning/PHASE-153 - password expiration.md, Decision 3). Those
// two are refused at every login, a batch job's too (the probe's J01),
// with what VMS 7.1 told the user at the terminal (C01, D01, B02); the
// messages' own texts are *System Messages*' ACNTEXPIR and PWDEXPIR.
// Which refusal wins when more than one applies is govax's choice.
func LoginRecord(f *uaf.File, username string, now time.Time) (uaf.Record, error) {
	r, ok := f.Find(username)

	switch {
	case !ok:
		return uaf.Record{}, loginError("NOSUCHUSER", "no such user")
	case r.Flags&uaf.FlagDISUSER != 0:
		return uaf.Record{}, loginError("DISUSER", "account is disabled")
	case r.CLI != "" && !strings.EqualFold(r.CLI, "DCL"):
		return uaf.Record{}, loginError("CLIFAIL", "error activating command interpreter "+r.CLI)
	case r.AccountExpired(now):
		e := loginError("ACNTEXPIR", "your account has expired - contact your system manager")
		e.Says = "Your account has expired; contact your system manager"

		return uaf.Record{}, e
	case r.Flags&uaf.FlagPWD_EXPIRED != 0:
		e := loginError("PWDEXPIR", "your password has expired - contact your system manager")
		e.Says = PasswordExpiredRefusal

		return uaf.Record{}, e
	}

	return *r, nil
}

// ConsoleLoginRecord is LoginRecord for a login at the console
// (docs/planning/PHASE-185 - console logins.md, D.6): the account named
// SYSTEM logs in there even with DISUSER set, as the Guide to System
// Security's 5.7.9 says ("you must log in on the system console where the
// SYSTEM account is always allowed to log in"), so that a guesser who
// disabled it (LGI_BRK_DISUSER) can't keep the system manager out. Every
// other check stands, and every other account is refused as anywhere.
// Whether VMS goes by the name or by UIC [1,4] is unconfirmed; govax goes
// by the name.
func ConsoleLoginRecord(f *uaf.File, username string, now time.Time) (uaf.Record, error) {
	r, ok := f.Find(username)
	if !ok || r.Flags&uaf.FlagDISUSER == 0 || !IsSystemAccount(r.Username) {
		return LoginRecord(f, username, now)
	}

	waived := *r
	waived.Flags &^= uaf.FlagDISUSER

	copied := &uaf.File{Accounts: []uaf.Record{waived}}

	rec, err := LoginRecord(copied, username, now)
	if err != nil {
		return uaf.Record{}, err
	}

	rec.Flags |= uaf.FlagDISUSER

	return rec, nil
}

// IsSystemAccount reports whether username is the SYSTEM account's, the
// one the console lets past DISUSER (ConsoleLoginRecord).
func IsSystemAccount(username string) bool {
	return strings.EqualFold(strings.TrimSpace(username), uaf.SystemRecord().Username)
}

// DisuserWarning is what a login of a disabled SYSTEM account at the
// console is told after it (docs/planning/PHASE-185 - console logins.md,
// D.6): govax's own, so that the system manager knows to clear the flag.
func DisuserWarning() string {
	return "%" + vmserrors.New(vmserrors.GOVAX_DISUSER).Error()
}

// PasswordExpiredRefusal is what VMS 7.1 told a user whose expired
// password could not be changed at login: refused for PWD_EXPIRED (the
// probe's B02), and ended after the welcome for LOCKPWD (L01).
const PasswordExpiredRefusal = "Your password has expired; contact your system manager"

// Login is what a process logging in is to get: the account's record as
// it was before this login, whether the login is interactive, its time,
// and the identifiers the account holds.
type Login struct {
	// Record is the account's record, its last-login times those of the
	// login before this one ($GETJPI's LAST_LOGIN_I and LAST_LOGIN_N).
	Record uaf.Record

	// Interactive is whether this is an interactive login (at a
	// terminal) rather than a batch or other non-interactive one; Remote,
	// for an interactive one, that its terminal is over the network.
	Interactive, Remote bool

	// RemoteJob is a login that isn't at a remote terminal and is a
	// remote job's all the same: a batch job that a remote process
	// submitted (remoteprivilege.go).
	RemoteJob bool

	// Time is the login's time, in VMS time.
	Time uint64

	// Rights are the identifiers the account holds, by value; an
	// identifier the file can't name is left out.
	Rights []security.Identifier
}

// BeginLogin is LOGINOUT's look at the authorization file for a login by
// username: the record (LoginRecord's checks), the identifiers it holds,
// and the login's time, which it notes in the record as the last
// interactive or non-interactive login.
func (s *System) BeginLogin(username string, interactive bool) (*Login, error) {
	return s.beginLogin(username, interactive, false)
}

// BeginConsoleLogin is BeginLogin for a login at the console (process
// 1's, or a session's on OPA0:): the record as ConsoleLoginRecord gives
// it, SYSTEM let past DISUSER (docs/planning/PHASE-185 - console
// logins.md, D.6).
func (s *System) BeginConsoleLogin(username string, interactive bool) (*Login, error) {
	return s.beginLogin(username, interactive, true)
}

// beginLogin is BeginLogin's and BeginConsoleLogin's.
func (s *System) beginLogin(username string, interactive, console bool) (*Login, error) {
	f, err := s.Authorization()
	if err != nil {
		return nil, err
	}

	now := s.now()

	record := LoginRecord
	if console {
		record = ConsoleLoginRecord
	}

	r, err := record(f, username, goTime(now))
	if err != nil {
		return nil, err
	}

	l := &Login{Record: r, Interactive: interactive, Time: now}

	l.Rights = heldRights(f, r.UIC)

	when := goTime(l.Time)

	err = s.UpdateAuthorization(func(f *uaf.File) error {
		rec, ok := f.Find(r.Username)
		if !ok {
			return nil // removed meanwhile: nothing to note
		}

		// An interactive login reports the account's login failures
		// (LastLogin.LoginFailures) and clears them; a batch login
		// leaves them for the next interactive one (testdata/fit184's
		// F02).
		if interactive {
			rec.LastInteractive = when
			rec.LoginFailures = 0
		} else {
			rec.LastNonInteractive = when
		}

		return nil
	})

	return l, err
}

// now is the System's time, or the host's when it has no clock.
func (s *System) now() uint64 {
	if s.Clock != nil {
		return s.Clock()
	}

	return vmsdef.Time(time.Now())
}

// Now is the system's time, as the authorization file keeps times (a
// moment; see goTime): the clock VMS's own time is read from, which a
// test, or SET TIME, may have set apart from the host's.
func (s *System) Now() time.Time { return goTime(s.now()) }

// goTime is the VMS time v as a Go time: VMS keeps local time, and the
// file keeps a moment, so v's wall-clock reading is taken in the host's
// zone. The zero time is VMS's 0.
func goTime(v uint64) time.Time {
	if v == 0 {
		return time.Time{}
	}

	w := vmsdef.GoTime(v)

	return time.Date(w.Year(), w.Month(), w.Day(), w.Hour(), w.Minute(), w.Second(), w.Nanosecond(), time.Local)
}

// vmsTime is goTime's inverse: 0 for the zero time.
func vmsTime(t time.Time) uint64 {
	if t.IsZero() {
		return 0
	}

	return vmsdef.Time(t.In(time.Local))
}

// LogIn makes the process the user l describes, as LOGINOUT does: its
// username, process name, account, and UIC (and its logical name
// tables'); its authorized privileges, and its process and current
// privileges the account's defaults; its priority; its quotas
// (Sysgen.LoginQuotas, which lays the configured PQL parameters over
// them); its rights, the environmental ones for the kind of login and
// the identifiers the account holds; its login time and the facts
// $GETJPI reports of the account (LastLogin). A remote job's login in a
// system with vax.multiuser.unprivileged set gets the privileges without
// RemoteWithheld, the backstop of that key's refusal (remoteprivilege.go).
func (env *Environment) LogIn(l *Login) {
	p, r := env.Process, l.Record

	p.Username, p.Name, p.Account = r.Username, r.Username, r.Account
	p.UIC = uint32(r.UIC)

	if env.Logicals != nil {
		env.Logicals.SetUIC(p.UIC)
	}

	// A remote job's login may go without the privileges that control
	// the system (remoteprivilege.go).
	authorized, defaults := env.withholdRemote(l, uint64(r.Privileges), uint64(r.DefaultPrivileges))

	p.AuthorizedPrivileges = authorized
	p.ProcessPrivileges = defaults
	p.CurrentPrivileges = defaults
	p.Priority, p.BasePriority, p.AuthorizedPriority = r.Priority, r.Priority, r.Priority

	env.System.Sysgen.LoginQuotas(p, r.Quotas)
	env.setJobTableQuota()

	rights := interactiveRights

	switch {
	case !l.Interactive:
		rights = batchRights
	case l.Remote:
		rights = remoteRights
	}

	p.Rights = slices.Clone(rights)

	for _, id := range l.Rights {
		if !slices.ContainsFunc(p.Rights, func(have security.Identifier) bool { return have.Value == id.Value }) {
			p.Rights = append(p.Rights, id)
		}
	}

	p.LoginTime = l.Time
	p.LastLogin = l.Previous()

	// The process's accounting begins with its login: what ran in its
	// context before (the system's boot, in process 1's) isn't the
	// user's, and CPU time may not exceed the time since the login.
	env.System.restartAccounting(env)
}

// Previous is what $GETJPI reports of the account: the logins before
// this one, the record's flags, and its limits.
func (l *Login) Previous() LastLogin {
	r := l.Record

	return LastLogin{
		Interactive:    vmsTime(r.LastInteractive),
		NonInteractive: vmsTime(r.LastNonInteractive),
		UAFFlags:       uint32(r.Flags),
		LoginFailures:  r.LoginFailures,
		MaxJobs:        r.Quotas.MAXJOBS,
		MaxAcctJobs:    r.Quotas.MAXACCTJOBS,
		MaxDetach:      r.Quotas.MAXDETACH,
		SharedFiles:    r.Quotas.SHRFILLM,
	}
}

// LastLogin is what $GETJPI reports of the account a process logged in
// as, beyond what the process itself has: the times of the last
// interactive and non-interactive logins before this one (0 for none,
// which F$GETJPI writes as 17-NOV-1858, the probe's round 2), the
// record's flags, the logins that failed since the last interactive one
// (JPI$_LOGIN_FAILURES), and the limits govax keeps but doesn't enforce.
// The login flags (JPI$_LOGIN_FLAGS) are always 0.
type LastLogin struct {
	Interactive, NonInteractive uint64

	UAFFlags uint32

	// LoginFailures is the account's count of failed logins before this
	// login (uaf.Record.LoginFailures), which an interactive login
	// cleared in the record.
	LoginFailures uint32

	MaxJobs, MaxAcctJobs, MaxDetach, SharedFiles uint32
}

// LastLoginText is the login banner's lines about the last logins, as
// VMS 7.1 writes them ("    Last interactive login on Sunday,
// 15-NOV-2026 17:19", testdata/uaf95's round 2): one for each kind that
// has happened, none for a first login. A day of one digit is padded with
// a space ("Saturday,  5-DEC-2026 22:02", testdata/usr144's terminal).
// After them comes the count of failed logins, if there were any, with
// three bells to draw the eye ("<BEL><BEL><BEL>        2 failures since
// last successful login", testdata/fit184's F01). An account with the
// DISREPORT flag is told none of it.
func (l LastLogin) LastLoginText() string {
	if uaf.Flags(l.UAFFlags)&uaf.FlagDISREPORT != 0 {
		return ""
	}

	var b strings.Builder

	line := func(kind string, v uint64) {
		if v != 0 {
			t := vmsdef.GoTime(v)
			b.WriteString("    Last " + kind + " login on " + t.Format("Monday, ") +
				strings.ToUpper(t.Format("_2-Jan-2006 15:04")) + "\n")
		}
	}

	line("interactive", l.Interactive)
	line("non-interactive", l.NonInteractive)

	switch n := l.LoginFailures; n {
	case 0:
	case 1:
		b.WriteString("\a\a\a        1 failure since last successful login\n")
	default:
		fmt.Fprintf(&b, "\a\a\a        %d failures since last successful login\n", n)
	}

	return b.String()
}

// UndoLogin takes back the note BeginLogin made of env's interactive
// login, its time as the account's last: a login abandoned at the change
// of an expired password, or ended by its LOCKPWD, isn't recorded as one
// (docs/planning/PHASE-153 - password expiration.md, the probe's X01 and
// L01). The last login's time goes back to the one before, and the login
// failures it cleared come back (govax's choice: no probe tried it).
func (env *Environment) UndoLogin() {
	env.loginUndone = true

	username, previous := env.Process.Username, goTime(env.Process.LastLogin.Interactive)

	_ = env.System.UpdateAuthorization(func(f *uaf.File) error {
		if r, ok := f.Find(username); ok {
			r.LastInteractive = previous
			r.LoginFailures = env.Process.LastLogin.LoginFailures
		}

		return nil
	})
}

// LoginUndone reports whether env's login was taken back (UndoLogin): a
// multiuser govax whose console session's login was abandoned exits with
// status 1, as a refused one does.
func (env *Environment) LoginUndone() bool { return env.loginUndone }
