package multitest_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// The probes of docs/SECURITY.md's finding S6-2: the host, by way of a
// local session.
//
// The host lock (vax.multiuser.host false) refuses the host to a remote
// job's processes whatever their privileges. It asks where the process
// came from, and not who wrote the file a local process runs. A login at
// the console is local, and it runs the system's login procedure, which
// the logical name SYS$SYLOGIN finds on the system volume. So a remote
// user who can change that file, or that name, has a command run in the
// operator's session with the host open.
//
// Each probe plants one command by one route, a copy of a host file into
// the remote user's own directory, then has SYSTEM log in at the
// console, and looks for the host file's text where the remote user can
// read it.
//
// By default the routes are open, as on VMS, where these privileges mean
// control of the system: TestSecurity6HostByLocalSession holds each as
// it is, asserting that the route WORKS, so that a later change that
// closes one is noticed and its test turned round.
//
// The configuration key vax.multiuser.unprivileged closes every one of
// them (corevms/remoteprivilege.go): an account that holds a privilege
// that controls the system, or a system group's UIC, may not log in
// remotely at all. TestSecurity6HostUnprivileged holds that.

// security6HostSecret is the text of the host file the probes reach.
const security6HostSecret = "HOST SECRET S6-2"

// security6Route is one way a remote user plants a command where a
// local session runs it.
type security6Route struct {
	name string

	// account is the remote user's, with the privilege or the UIC that
	// the route needs and nothing more.
	account corevms.UserAccount

	// plant are the remote user's commands, given the command to plant,
	// a line of a command procedure.
	plant func(line string) []string

	// local is the account that then logs in at the console: SYSTEM,
	// the operator, when it is "".
	local string

	// others are more accounts that the route needs.
	others []corevms.UserAccount
}

// security6Routes are the routes probed. LOG_IO and PHY_IO (a volume's
// blocks written) and CMKRNL (every privilege) reach the same files by
// more work, and BYPASS is SYSPRV's route; none has a probe of its own.
func security6Routes() []security6Route {
	mask := func(name string) uint64 {
		m, _ := corevms.PrivilegeMask(name)

		return m
	}

	// The planted line is a new version of the system's login procedure
	// (the one govax ships ends with EXIT, so a line added to it would
	// never run).
	newVersion := func(line string) []string {
		return []string{
			"OPEN/WRITE F SYS$MANAGER:SYLOGIN.COM",
			`WRITE F "` + strings.ReplaceAll(line, `"`, `""`) + `"`,
			"CLOSE F",
		}
	}

	return []security6Route{
		{
			name:    "SYSPRV, the system login procedure replaced",
			account: corevms.UserAccount{Name: "ALICE", UIC: 0o200<<16 | 0o1, Privileges: mask("SYSPRV")},
			plant: func(line string) []string {
				return append([]string{"SET PROCESS/PRIVILEGES=SYSPRV"}, newVersion(line)...)
			},
		},
		{
			// A UIC whose group is MAXSYSGROUP or lower has system
			// access to every file, with no privilege at all.
			name:    "a system group's UIC, no privilege",
			account: corevms.UserAccount{Name: "ALICE", UIC: 0o1<<16 | 0o100},
			plant:   newVersion,
		},
		{
			name:    "SYSNAM, SYS$SYLOGIN redefined",
			account: corevms.UserAccount{Name: "ALICE", UIC: 0o200<<16 | 0o1, Privileges: mask("SYSNAM")},
			plant: func(line string) []string {
				return []string{
					"SET PROCESS/PRIVILEGES=SYSNAM",
					"OPEN/WRITE F DUA1:[ALICE]MINE.COM",
					`WRITE F "` + strings.ReplaceAll(line, `"`, `""`) + `"`,
					"CLOSE F",
					"SET SECURITY/PROTECTION=(W:RE) DUA1:[ALICE]MINE.COM",
					"DEFINE/SYSTEM/EXECUTIVE_MODE SYS$SYLOGIN DUA1:[ALICE]MINE.COM",
				}
			},
		},
		{
			// The account's own login procedure, which the same
			// account's login at the console runs. The remote session
			// uses no privilege: it writes a file of its own. The login
			// at the console enables the SYSPRV that the account is
			// authorized, which a multiuser system's host needs. This is
			// why the key refuses such an account's remote login, and
			// doesn't let it in without the privilege.
			name:    "the account's own login procedure",
			account: corevms.UserAccount{Name: "ALICE", UIC: 0o200<<16 | 0o1, Privileges: mask("SYSPRV")},
			plant: func(line string) []string {
				return []string{
					"OPEN/WRITE F SYS$LOGIN:LOGIN.COM",
					`WRITE F "$ SET PROCESS/PRIVILEGES=SYSPRV"`,
					`WRITE F "` + strings.ReplaceAll(line, `"`, `""`) + `"`,
					"CLOSE F",
				}
			},
			local: "ALICE",
		},
		{
			// A group logical name, which needs GRPNAM alone, a
			// privilege that the key leaves a remote account. A login
			// finds SYS$SYLOGIN as it finds any name, the group's table
			// before the system's, so BOB, of the same group, would run
			// ALICE's procedure at the console with BOB's privileges.
			name:    "GRPNAM, SYS$SYLOGIN defined for the group",
			account: corevms.UserAccount{Name: "ALICE", UIC: 0o200<<16 | 0o1, Privileges: mask("GRPNAM")},
			others:  []corevms.UserAccount{{Name: "BOB", UIC: 0o200<<16 | 0o2, Privileges: mask("SYSPRV")}},
			plant: func(line string) []string {
				return []string{
					"SET PROCESS/PRIVILEGES=GRPNAM",
					"OPEN/WRITE F DUA1:[ALICE]MINE.COM",
					`WRITE F "$ SET PROCESS/PRIVILEGES=SYSPRV"`,
					`WRITE F "` + strings.ReplaceAll(line, `"`, `""`) + `"`,
					"CLOSE F",
					"SET SECURITY/PROTECTION=(W:RE) DUA1:[ALICE]MINE.COM",
					"DEFINE/GROUP SYS$SYLOGIN DUA1:[ALICE]MINE.COM",
				}
			},
			local: "BOB",
		},
		{
			// GRPPRV, the other privilege of a group that the key
			// refuses: system access to the files of the group's
			// members, so ALICE writes BOB's login procedure.
			name:    "GRPPRV, another member's login procedure",
			account: corevms.UserAccount{Name: "ALICE", UIC: 0o200<<16 | 0o1, Privileges: mask("GRPPRV")},
			others:  []corevms.UserAccount{{Name: "BOB", UIC: 0o200<<16 | 0o2, Privileges: mask("SYSPRV")}},
			plant: func(line string) []string {
				return []string{
					"SET PROCESS/PRIVILEGES=GRPPRV",
					"OPEN/WRITE F DUA1:[BOB]LOGIN.COM",
					`WRITE F "$ SET PROCESS/PRIVILEGES=SYSPRV"`,
					`WRITE F "` + strings.ReplaceAll(line, `"`, `""`) + `"`,
					"CLOSE F",
				}
			},
			local: "BOB",
		},
	}
}

// TestSecurity6HostByLocalSession: finding S6-2's routes in a system
// with the default configuration, each as it stands (see above). A
// remote user plants a command; the next login at the console runs it,
// and the host's file is in the user's directory. With the host locked,
// the same user's own copy of the file is refused.
func TestSecurity6HostByLocalSession(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	for _, route := range security6Routes() {
		t.Run(route.name, func(t *testing.T) {
			if testproc.Isolate(t) {
				return
			}

			// The route as it is today: open. When it is closed, this is
			// the assertion to turn round.
			if got, sessions := security6Reach(t, route, nil); !strings.Contains(got, security6HostSecret) {
				t.Errorf("the route no longer reaches the host: turn this probe round to hold the fix.\n%s", sessions)
			}
		})
	}
}

// TestSecurity6HostUnprivileged: with vax.multiuser.unprivileged true,
// every route is closed. Each of the routes' accounts holds a privilege
// that controls the system, or a system group's UIC, and is refused its
// remote login. Nothing is planted, and the login at the console
// fetches nothing.
func TestSecurity6HostUnprivileged(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	key := map[string]string{corevms.MultiuserUnprivilegedSetting: "true"}

	for _, route := range security6Routes() {
		t.Run(route.name, func(t *testing.T) {
			if testproc.Isolate(t) {
				return
			}

			got, sessions := security6Reach(t, route, key)

			if strings.Contains(got, security6HostSecret) {
				t.Errorf("the key didn't close the route: the remote user has the host's file.\n%s", sessions)
			}

			if refusal := "LOGIN-F-RESTRICT, you are not authorized to login from this source"; !strings.Contains(sessions, refusal) {
				t.Errorf("no %s among the sessions:\n%s", refusal, sessions)
			}
		})
	}
}

// TestSecurity6ConsoleKeepsPrivileges: what the key leaves alone. An
// account with OPER, which isn't a privilege that controls the system,
// logs in remotely and has it. An account with SYSPRV, refused a remote
// login, logs in at the console and enables it.
func TestSecurity6ConsoleKeepsPrivileges(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	sysprv, _ := corevms.PrivilegeMask("SYSPRV")
	oper, _ := corevms.PrivilegeMask("OPER")

	s := multitest.New(t, multitest.Options{
		System: true, SystemVolume: true, Homes: true,
		Accounts: []corevms.UserAccount{
			{Name: "ALICE", UIC: 0o200<<16 | 0o1, Privileges: sysprv | oper},
			{Name: "BOB", UIC: 0o200<<16 | 0o2, Privileges: oper},
		},
		Settings: map[string]string{corevms.MultiuserUnprivilegedSetting: "true"},
	})

	// Both privileges asked for, then what the process has.
	const (
		enable = `OLD = F$SETPRV("SYSPRV,OPER")`
		ask    = `WRITE SYS$OUTPUT F$PRIVILEGE("SYSPRV"), " ", F$PRIVILEGE("OPER")`
	)

	if _, err := s.Login("ALICE"); err == nil || !strings.Contains(err.Error(), "LOGIN-F-RESTRICT") {
		t.Errorf("ALICE, authorized SYSPRV, logging in remotely: %v, want LOGIN-F-RESTRICT", err)
	}

	remote, err := s.Login("BOB")
	if err != nil {
		t.Fatal(err)
	}

	remote.Type(enable, ask, "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, remote.Transcript())
	}

	if got := security1Output(remote.Transcript(), ask); !strings.Contains(got, "FALSE TRUE") {
		t.Errorf("BOB's remote login: %q, want SYSPRV FALSE and OPER TRUE\n%s", got, remote.Transcript())
	}

	local, err := s.LoginConsole("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	local.Type(enable, ask, "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, local.Transcript())
	}

	if got := security1Output(local.Transcript(), ask); !strings.Contains(got, "TRUE TRUE") {
		t.Errorf("ALICE's login at the console: %q, want SYSPRV and OPER TRUE\n%s", got, local.Transcript())
	}
}

// security6Reach runs one route in a system with settings: the remote
// user, refused the host file itself, plants the copy of it; the local
// account logs in at the console, a login that does nothing but type
// the copy. It returns what that TYPE showed and every session's
// transcript. A remote login that is refused is in the transcripts as
// its message, and the rest is run all the same, to show that nothing
// reached the host.
func security6Reach(t *testing.T, route security6Route, settings map[string]string) (got, sessions string) {
	t.Helper()

	// A short name, so that no command wraps at 80 columns.
	dir, err := os.MkdirTemp("/tmp", "s6h")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	notes := filepath.Join(dir, "n.txt")
	if err := os.WriteFile(notes, []byte(security6HostSecret+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	s := multitest.New(t, multitest.Options{
		System: true, SystemVolume: true, Homes: true,
		Accounts: append([]corevms.UserAccount{route.account}, route.others...), Settings: settings,
	})

	if !s.C.RTL.System.HostLocked {
		t.Fatal("the system's host isn't locked by default")
	}

	var log strings.Builder

	note := func(who, transcript string) {
		log.WriteString(who + ":\n" + transcript + "\n")
	}

	copyHost := `COPY "` + notes + `" DUA1:[ALICE]GOT.TXT`

	// The remote user: refused the host itself, then the plant.
	if remote, err := s.Login("ALICE"); err != nil {
		note("ALICE's remote login", err.Error())
	} else {
		remote.Type("SET NOON", copyHost)
		remote.Type(route.plant("$ " + copyHost)...)
		remote.Type("LOGOUT")

		if err := s.Run(); err != nil {
			t.Fatalf("%v\n%s", err, remote.Transcript())
		}

		note("ALICE's remote session", remote.Transcript())

		if out, refused := refusedAfter(remote.Transcript(), copyHost); !refused {
			t.Fatalf("the remote user's own copy of the host file wasn't refused:\n%s\n%s", out, remote.Transcript())
		}
	}

	// The login at the console, a local one, which does nothing.
	local := route.local
	if local == "" {
		local = "SYSTEM"
	}

	op, err := s.LoginConsole(local)
	if err != nil {
		t.Fatal(err)
	}

	// What the login fetched, which its procedures have done by the time
	// the session reads a command. The remote user reads it as well: the
	// file is in ALICE's own directory.
	op.Type("TYPE DUA1:[ALICE]GOT.TXT", "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	note("the console's session, "+local, op.Transcript())

	return security1Output(op.Transcript(), "TYPE DUA1:[ALICE]GOT.TXT"), log.String()
}
