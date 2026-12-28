package corevms

import (
	"time"

	"github.com/tucats/govax/internal/uaf"
)

// Remote logins without the privileges that control the system
// (docs/SECURITY.md, finding S6-2).
//
// The host lock (hostaccess.go) refuses the host to a remote job's
// processes whatever their privileges. It asks where a process came
// from, not who wrote the file that a local process runs. A login at the
// console is local, and it runs the system's login procedure and the
// system's images with the host open. So a remote user who can change
// those files, or the system's logical names, reaches the host at the
// operator's next login.
//
// What lets a remote user do that is privilege. With the configuration
// key vax.multiuser.unprivileged true, no remote job has any of it,
// because an account that holds it may not log in remotely at all
// (LOGIN-F-RESTRICT, VMS's refusal of a login class). Two kinds of
// account are refused:
//
//   - One whose authorized or default privileges include any that the
//     Guide to System Security classes as "All", the "potential to
//     control the system" (its Appendix A), or GRPNAM or GRPPRV:
//     RemoteWithheld. The two group privileges are there because each
//     changes what another member of the group runs at a login: GRPNAM
//     defines the group's logical names, which a login finds before the
//     system's (SYS$SYLOGIN, SYS$SYSTEM), and GRPPRV writes the
//     members' files, their login procedures among them. A privileged
//     account of the same group would run that at the console (the
//     finding's fifth and sixth probes).
//
//   - One whose UIC group is MAXSYSGROUP or lower. Such a UIC has the
//     system category of every protection code with no privilege, and it
//     owns the system's files.
//
// The login is refused, and not let in without the privileges, because
// an account's remote session writes the account's own files, its login
// procedure among them, which the same account's login at the console
// would then run with every privilege the account holds (finding S6-2's
// fourth probe).
//
// The refusal is asked wherever a remote job logs in: at an SSH or web
// terminal, for a batch job that a remote process submitted, and for a
// detached LOGINOUT that a remote process ran. Behind it, LogIn gives
// every remote job's login the account's privileges without
// RemoteWithheld, in the authorized mask as well as the default one, so
// that a login some new path lets by still has none of them
// (withholdRemote).
//
// The key's default is false: remote logins hold what their accounts
// give them, as on VMS, and a system manager may work over SSH.
//
// An image installed with privileges still gives them to whoever runs
// it: that is the operator's own grant, to one program. A login at the
// console is never changed by the key.

// MultiuserUnprivilegedSetting is the configuration key that, true,
// refuses the remote login of an account that holds a privilege that
// controls the system, or whose UIC is in a system group. The machine
// reads it into System.RemoteUnprivileged.
const MultiuserUnprivilegedSetting = "vax.multiuser.unprivileged"

// remoteWithheldNames are the privileges no remote job has under the
// key: the Guide to System Security's category "All" (OpenVMS VAX 6.0,
// Appendix A; DETACH is IMPERSONATE's older name, the same bit), and
// the two group privileges that reach another member's login (see
// above).
var remoteWithheldNames = []string{
	"BYPASS", "CMEXEC", "CMKRNL", "DETACH", "DOWNGRADE", "GRPNAM", "GRPPRV", "LOG_IO",
	"PFNMAP", "PHY_IO", "SETPRV", "SHARE", "SYSNAM", "SYSPRV", "UPGRADE",
}

// RemoteWithheld is the mask of remoteWithheldNames.
var RemoteWithheld = func() uint64 {
	var mask uint64

	for _, name := range remoteWithheldNames {
		mask |= privilegeBit(name)
	}

	return mask
}()

// RemoteWithheldNames are the names of the privileges in RemoteWithheld,
// for a document or a message that lists them.
func RemoteWithheldNames() []string { return append([]string(nil), remoteWithheldNames...) }

// RemoteRules are a system's rules for remote logins, as a listener's
// goroutine may hold them: a copy, which touches nothing of the machine.
type RemoteRules struct {
	// Unprivileged is the key vax.multiuser.unprivileged.
	Unprivileged bool

	// MaxSysGroup is the highest UIC group that is a system group
	// (SYSGEN's MAXSYSGROUP).
	MaxSysGroup uint32
}

// RemoteRules returns the system's rules for remote logins as they are
// now.
func (s *System) RemoteRules() RemoteRules {
	return RemoteRules{Unprivileged: s.RemoteUnprivileged, MaxSysGroup: s.Sysgen.MaxSysGroup}
}

// Refuses reports whether the rules refuse r's account a remote login:
// under the key, an account in a system group, or one that holds a
// withheld privilege, authorized or by default.
func (rules RemoteRules) Refuses(r uaf.Record) bool {
	if !rules.Unprivileged {
		return false
	}

	return uint32(r.UIC)>>16 <= rules.MaxSysGroup || uint64(r.Privileges|r.DefaultPrivileges)&RemoteWithheld != 0
}

// Check is CheckRemoteLogin under the rules: an account they refuse is
// RemoteRefused whatever its password, at the same cost as any other
// refusal.
func (rules RemoteRules) Check(f *uaf.File, username, password string, now time.Time) RemoteCheck {
	if r, err := LoginRecord(f, username, now); err == nil && rules.Refuses(r) {
		_, _ = uaf.CheckPassword(decoy(), password)

		return RemoteRefused
	}

	return CheckRemoteLogin(f, username, password, now)
}

// Possible is RemoteLoginPossible under the rules: whether any account
// in f could log in remotely at now.
func (rules RemoteRules) Possible(f *uaf.File, now time.Time) bool {
	for _, a := range f.Accounts {
		if r, err := LoginRecord(f, a.Username, now); err == nil && remoteAccount(r) && !rules.Refuses(r) {
			return true
		}
	}

	return false
}

// errRemoteRestricted is the refusal of a remote login the rules don't
// allow: VMS's for a login class an account may not use (System
// Messages: "RESTRICT, you are not authorized to login from this
// source").
func errRemoteRestricted() *LoginError {
	return loginError("RESTRICT", "you are not authorized to login from this source")
}

// remoteLoginRefusal is the system's look at a login of a remote job to
// r's account, wherever the login comes from (a terminal, a batch job, a
// detached LOGINOUT): nil, or the refusal. The listeners ask the same
// rule before any process exists (RemoteRules.Check); this is the
// machine's own, which holds whatever started the login.
func (s *System) remoteLoginRefusal(r uaf.Record) *LoginError {
	if s.RemoteRules().Refuses(r) {
		return errRemoteRestricted()
	}

	return nil
}

// withholdRemote takes RemoteWithheld from l's account's privileges when
// the login is a remote job's and the key is set: LogIn's, so that every
// login gets it. An account with any of them is refused before this
// (remoteLoginRefusal), so it changes nothing unless a login got past
// the refusal.
func (env *Environment) withholdRemote(l *Login, authorized, defaults uint64) (uint64, uint64) {
	if env.System == nil || !env.System.RemoteUnprivileged {
		return authorized, defaults
	}

	if !l.Remote && !l.RemoteJob && !env.RemoteOrigin() {
		return authorized, defaults
	}

	return authorized &^ RemoteWithheld, defaults &^ RemoteWithheld
}
