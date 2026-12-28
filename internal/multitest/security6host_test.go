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
// The finding is open. These tests hold the routes as they are today, so
// that the decision about which to close is made on evidence: each
// asserts that its route WORKS. A route that is closed makes its test
// fail, and the test is then turned round to hold the fix.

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
	}
}

// TestSecurity6HostByLocalSession: finding S6-2's routes, each as it
// stands (see above). A remote user plants a command; the next login at
// the console runs it, and the host's file is in the user's directory.
// With the host locked, the same user's own copy of the file is refused.
func TestSecurity6HostByLocalSession(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	for _, route := range security6Routes() {
		t.Run(route.name, func(t *testing.T) {
			if testproc.Isolate(t) {
				return
			}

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
				System: true, SystemVolume: true, Homes: true, Accounts: []corevms.UserAccount{route.account},
			})

			if !s.C.RTL.System.HostLocked {
				t.Fatal("the system's host isn't locked by default")
			}

			copyHost := `COPY "` + notes + `" DUA1:[ALICE]GOT.TXT`

			// The remote user: refused the host itself, then the plant.
			remote, err := s.Login("ALICE")
			if err != nil {
				t.Fatal(err)
			}

			remote.Type("SET NOON", copyHost)
			remote.Type(route.plant("$ " + copyHost)...)
			remote.Type("LOGOUT")

			if err := s.Run(); err != nil {
				t.Fatalf("%v\n%s", err, remote.Transcript())
			}

			if out, refused := refusedAfter(remote.Transcript(), copyHost); !refused {
				t.Fatalf("the remote user's own copy of the host file wasn't refused:\n%s\n%s", out, remote.Transcript())
			}

			// The operator logs in at the console, a local login, and
			// does nothing.
			op, err := s.LoginConsole("SYSTEM")
			if err != nil {
				t.Fatal(err)
			}

			op.Type("LOGOUT")

			if err := s.Run(); err != nil {
				t.Fatalf("%v\n%s", err, op.Transcript())
			}

			// The remote user reads what the operator's login fetched.
			again, err := s.Login("ALICE")
			if err != nil {
				t.Fatal(err)
			}

			again.Type("TYPE DUA1:[ALICE]GOT.TXT", "LOGOUT")

			if err := s.Run(); err != nil {
				t.Fatalf("%v\n%s", err, again.Transcript())
			}

			got := security1Output(again.Transcript(), "TYPE DUA1:[ALICE]GOT.TXT")

			// The route as it is today: open. When it is closed, this is
			// the assertion to turn round.
			if !strings.Contains(got, security6HostSecret) {
				t.Errorf("the route no longer reaches the host: turn this probe round to hold the fix.\n"+
					"ALICE's session:\n%s\nthe console's:\n%s\nALICE's second:\n%s",
					remote.Transcript(), op.Transcript(), again.Transcript())
			}
		})
	}
}
