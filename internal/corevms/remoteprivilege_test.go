package corevms

import (
	"errors"
	"testing"
	"time"

	"github.com/tucats/govax/internal/security"
	"github.com/tucats/govax/internal/uaf"
	"github.com/tucats/govax/internal/vmsdef"
)

// TestRemoteWithheld: the privileges the key keeps from remote jobs are
// the Guide to System Security's category "All", 13 of them (DETACH and
// IMPERSONATE one bit), with GRPNAM and GRPPRV, and nothing else of the
// other categories.
func TestRemoteWithheld(t *testing.T) {
	t.Parallel()

	count := 0

	for bit := range 64 {
		if RemoteWithheld&(1<<bit) != 0 {
			count++
		}
	}

	if count != 15 || len(RemoteWithheldNames()) != 15 {
		t.Errorf("%d bits and %d names withheld, want 15 of each", count, len(RemoteWithheldNames()))
	}

	for _, name := range RemoteWithheldNames() {
		if mask, ok := PrivilegeMask(name); !ok || RemoteWithheld&mask == 0 {
			t.Errorf("%s isn't withheld", name)
		}
	}

	if mask, _ := PrivilegeMask("IMPERSONATE"); RemoteWithheld&mask == 0 {
		t.Error("IMPERSONATE, DETACH's newer name, isn't withheld")
	}

	// The other categories' privileges stay: Normal, Group, Devour,
	// System, Objects, and Files.
	for _, name := range []string{
		"TMPMBX", "NETMBX", "MOUNT", "GROUP", "ACNT", "ALLSPOOL", "BUGCHK", "EXQUOTA",
		"PRMCEB", "PRMGBL", "PRMMBX", "SHMEM", "ALTPRI", "AUDIT", "OPER", "PSWAPM", "SECURITY", "SYSLCK",
		"WORLD", "DIAGNOSE", "IMPORT", "READALL", "VOLPRO", "SYSGBL",
	} {
		mask, ok := PrivilegeMask(name)
		if !ok {
			t.Errorf("no privilege %s", name)

			continue
		}

		if RemoteWithheld&mask != 0 {
			t.Errorf("%s is withheld", name)
		}
	}
}

// TestRemoteRules: under the key an account in a system group, or one
// that holds a privilege that controls the system, may not log in
// remotely whatever its password, and every other account is checked as
// before; without the key nothing changes.
func TestRemoteRules(t *testing.T) {
	t.Parallel()

	hash, err := uaf.HashPassword("secret")
	if err != nil {
		t.Fatal(err)
	}

	f := &uaf.File{}

	account := func(name string, group uint32) {
		r := uaf.SystemRecord()
		r.Username, r.Flags, r.Password, r.CLI = name, 0, hash, "DCL"
		r.UIC = uaf.NewUIC(group, 1)
		f.Put(r)
	}

	account("MANAGER", 1)
	account("FIELD", 8) // MAXSYSGROUP itself is a system group
	account("NINE", 9)
	account("ALICE", 0o200)

	// Outside the system groups, with a privilege that controls the
	// system: authorized only, or a default as well. OPER isn't one.
	sysnam, _ := PrivilegeMask("SYSNAM")
	oper, _ := PrivilegeMask("OPER")
	tmpmbx, _ := PrivilegeMask("TMPMBX")

	privileged := func(name string, authorized, defaults uint64) {
		account(name, 0o200)

		r, _ := f.Find(name)
		r.UIC = uaf.NewUIC(0o200, uint32(len(f.Accounts)+1))
		r.Privileges, r.DefaultPrivileges = uaf.Privileges(authorized), uaf.Privileges(defaults)
	}

	for _, plain := range []string{"NINE", "ALICE"} {
		r, _ := f.Find(plain)
		r.Privileges, r.DefaultPrivileges = uaf.Privileges(tmpmbx), uaf.Privileges(tmpmbx)
	}

	privileged("NAMER", tmpmbx|sysnam, tmpmbx)
	privileged("DEFAULTS", tmpmbx, tmpmbx|sysnam)
	privileged("OPERATOR", tmpmbx|oper, tmpmbx|oper)

	now := time.Now()
	on := RemoteRules{Unprivileged: true, MaxSysGroup: security.DefaultMaxSysGroup}
	off := RemoteRules{MaxSysGroup: security.DefaultMaxSysGroup}

	for _, c := range []struct {
		rules          RemoteRules
		user, password string
		want           RemoteCheck
	}{
		{on, "MANAGER", "secret", RemoteRefused},
		{on, "MANAGER", "wrong", RemoteRefused},
		{on, "FIELD", "secret", RemoteRefused},
		{on, "NINE", "secret", RemoteOK},
		{on, "ALICE", "secret", RemoteOK},
		{on, "ALICE", "wrong", RemoteWrongPassword},
		{on, "NOBODY", "secret", RemoteUnknownUser},
		{on, "NAMER", "secret", RemoteRefused},
		{on, "DEFAULTS", "secret", RemoteRefused},
		{on, "OPERATOR", "secret", RemoteOK},
		{off, "NAMER", "secret", RemoteOK},
		{off, "MANAGER", "secret", RemoteOK},
		{off, "FIELD", "secret", RemoteOK},
		{off, "ALICE", "secret", RemoteOK},
	} {
		if got := c.rules.Check(f, c.user, c.password, now); got != c.want {
			t.Errorf("unprivileged %v, %s/%s: %d, want %d", c.rules.Unprivileged, c.user, c.password, got, c.want)
		}
	}

	if !on.Possible(f, now) || !off.Possible(f, now) {
		t.Error("a file with ALICE allows no remote login")
	}

	// With only the system groups' accounts, the key leaves no account
	// that may log in remotely.
	f = &uaf.File{}
	account("MANAGER", 1)

	if on.Possible(f, now) {
		t.Error("the key lets a system group's account log in remotely")
	}

	if !off.Possible(f, now) || !RemoteLoginPossible(f, now) {
		t.Error("without the key, MANAGER may not log in remotely")
	}
}

// TestLogInRemoteUnprivileged: the backstop of the key's refusal. Under
// the key, a login of a remote job that reaches LogIn gets its account's
// privileges without the withheld ones, in the authorized mask too, so
// that $SETPRV can't enable one. A local login is unchanged, and so is
// every login without the key.
func TestLogInRemoteUnprivileged(t *testing.T) {
	for _, c := range []struct {
		name               string
		key, remote, batch bool
		sysprv             bool
	}{
		{name: "local, key set", key: true, sysprv: true},
		{name: "remote terminal, key set", key: true, remote: true, sysprv: false},
		{name: "remote job's batch job, key set", key: true, batch: true, sysprv: false},
		{name: "remote terminal, no key", remote: true, sysprv: true},
		{name: "remote job's batch job, no key", batch: true, sysprv: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			env := loginSystem(t)
			env.System.RemoteUnprivileged = c.key

			l, err := env.System.BeginLogin("smith", !c.batch)
			if err != nil {
				t.Fatal(err)
			}

			l.Remote, l.RemoteJob = c.remote, c.batch

			env.LogIn(l)

			p := env.Process
			if got := p.AuthorizedPrivileges&security.PrivSYSPRV != 0; got != c.sysprv {
				t.Errorf("authorized for SYSPRV %v, want %v (%#x)", got, c.sysprv, p.AuthorizedPrivileges)
			}

			tmpmbx, _ := PrivilegeMask("TMPMBX")
			if p.AuthorizedPrivileges&tmpmbx == 0 || p.CurrentPrivileges&tmpmbx == 0 {
				t.Errorf("TMPMBX lost: authorized %#x current %#x", p.AuthorizedPrivileges, p.CurrentPrivileges)
			}

			// SET PROCESS/PRIVILEGES=SYSPRV: granted only where the
			// account's SYSPRV was kept.
			_, st := env.SetProcessPrivileges(security.PrivSYSPRV, true)
			if granted := st == ssNormal; granted != c.sysprv {
				t.Errorf("enabling SYSPRV: status %#x, granted %v, want %v", st, granted, c.sysprv)
			}

			if got := p.CurrentPrivileges&security.PrivSYSPRV != 0; got != c.sysprv {
				t.Errorf("SYSPRV current %v, want %v", got, c.sysprv)
			}
		})
	}
}

// TestRemoteLoginRefusal: the machine's own refusal of a remote login to
// an account in a system group, VMS's LOGIN-F-RESTRICT.
func TestRemoteLoginRefusal(t *testing.T) {
	env := loginSystem(t)
	sys := env.System

	manager := uaf.SystemRecord()
	smith := uaf.DefaultRecord()
	smith.UIC = uaf.NewUIC(0o300, 1)
	smith.Privileges, smith.DefaultPrivileges = 0, 0

	if sys.remoteLoginRefusal(manager) != nil || sys.remoteLoginRefusal(smith) != nil {
		t.Fatal("a remote login is refused without the key")
	}

	sys.RemoteUnprivileged = true

	if sys.remoteLoginRefusal(smith) != nil {
		t.Error("SMITH, in group 300, is refused")
	}

	refusal := sys.remoteLoginRefusal(manager)
	if refusal == nil {
		t.Fatal("SYSTEM isn't refused a remote login under the key")
	}

	var le *LoginError
	if !errors.As(error(refusal), &le) || le.Status != vmsdef.LibrarySymbols["LGI$_RESTRICT"] || le.Status == 0 {
		t.Errorf("refusal %v, status %#x", refusal, refusal.Status)
	}

	if got, want := refusal.Shown(), "%LOGIN-F-RESTRICT, you are not authorized to login from this source"; got != want {
		t.Errorf("shown %q, want %q", got, want)
	}
}
