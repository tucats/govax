package multitest

import (
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
)

// The multiuser program's milestone (docs/planning/PHASE-151 - multiuser
// close-out.md, subtasks 2 and 3), shared by its two tests: on virtual
// lines (this package's TestMilestone) and over SSH (internal/sshline's
// TestSSHMilestone). Both log in the same four users, give each the same
// script, and hold the result to the same checks; they differ only in
// how the users' keys reach their terminals. The programs and procedures
// are testdata/mu151/milestone, whose README says what each user does.

// MilestoneUsers are the milestone's four users, in the order they log
// in. All four are in group [200] (MilestoneAccounts).
var MilestoneUsers = []string{"ALICE", "BOB", "CAROL", "DAVE"}

// MilestoneAccounts are the four users' accounts.
var MilestoneAccounts = []corevms.UserAccount{
	{Name: "ALICE", UIC: 0o200<<16 | 0o1},
	{Name: "BOB", UIC: 0o200<<16 | 0o2},
	{Name: "CAROL", UIC: 0o200<<16 | 0o3},
	{Name: "DAVE", UIC: 0o200<<16 | 0o4},
}

// MilestoneScripts are the lines each user types, one at each prompt.
// DAVE's script stops before his SHOW TIME, which each test types while
// CAROL's SPIN runs, and his LOGOUT.
//
// The users keep in step through flag files: everyone's APPEND.COM waits
// until all four have the shared file open; BOB runs MBXB once ALICE's
// MBXA has named its mailboxes; and CAROL runs SPIN once the mail is done
// and DAVE is ready for it, so that nothing else computes while it runs.
var MilestoneScripts = map[string][]string{
	"ALICE": {"FORTRAN MBXA", "LINK MBXA", "@APPEND", "RUN MBXA", `WRITE SYS$OUTPUT "ALICE DONE"`},
	"BOB": {
		"PLI HELLO", "LINK HELLO", "RUN HELLO", "FORTRAN MBXB", "LINK MBXB", "@APPEND",
		"@WAITFOR DUA1:[ALICE]MBX.RDY", "RUN MBXB",
		"OPEN/WRITE F DUA1:[SHARED]MAIL.DONE", "CLOSE F", `WRITE SYS$OUTPUT "BOB DONE"`,
	},
	"CAROL": {
		"MACRO SPIN", "LINK SPIN", "@APPEND",
		"@WAITFOR DUA1:[SHARED]MAIL.DONE DUA1:[SHARED]DAVE.READY",
		"RUN SPIN", `WRITE SYS$OUTPUT "CAROL DONE"`,
	},
	"DAVE": {
		"MACRO GREET", "LINK GREET", "RUN GREET", "@APPEND",
		"DEFINE/DEVICE MDA5 /MAXBLOCK=1000", "MOUNT MDA5: DAVEVOL",
		"COPY GREET.MAR MDA5:[000000]", "DIRECTORY MDA5:[000000]",
		"OPEN/WRITE F DUA1:[SHARED]DAVE.READY", "CLOSE F",
	},
}

// MilestoneOperator is what the operator types at the console once DAVE
// has logged out and the others are done: the private volume's device
// is asked for, then the broadcast, the list of users, and the shutdown.
var MilestoneOperator = []string{
	"SHOW DEVICE MDA5", `REPLY/ALL "THE SYSTEM IS GOING DOWN"`, "SHOW USERS", "LOGOUT/SHUTDOWN",
}

// MilestoneDone is the line a user's script ends with once their part
// is done: "ALICE DONE". DAVE's ends with his logout instead.
func MilestoneDone(user string) string { return user + " DONE\n" }

// milestoneWants are what each user's session must have written.
var milestoneWants = map[string][]string{
	"ALICE": {"ALICE APPENDED 20\n", "ALICE GOT: HELLO FROM BOB\n", "ALICE DONE\n"},
	"BOB": {
		"BOB'S PROGRAM: SUM OF SQUARES", " 385\n", "BOB APPENDED 20\n",
		"BOB GOT: HELLO FROM ALICE\n", "BOB DONE\n",
	},
	"CAROL": {"CAROL APPENDED 20\n", "SPIN STARTED\nSPIN DONE\n", "CAROL DONE\n"},
	"DAVE":  {"DAVE'S PROGRAM RAN\n", "DAVE APPENDED 20\n", "GREET.MAR;1", "SHOW TIME\n", "logged out at"},
}

// milestoneConsoleWants are what the console session must have written.
var milestoneConsoleWants = []string{
	"$ SHOW DEVICE MDA5\n%SYSTEM-W-NOSUCHDEV",
	"THE SYSTEM IS GOING DOWN",
	"Total number of users = 4,",
	"Shutting down VMS and logging out 4 users.",
}

// milestoneDir is testdata/mu151/milestone, found from this file's own
// place, so that any package's test can use it.
func milestoneDir() string {
	_, file, _, _ := runtime.Caller(0)

	return filepath.Join(filepath.Dir(file), "..", "..", "testdata", "mu151", "milestone")
}

// SetUpMilestone copies the milestone's programs and procedures to the
// users' homes on DUA1 (the System needs Options.Homes and the four
// MilestoneAccounts), and makes the shared directory, DUA1:[SHARED],
// where anyone may make a file, and the shared file in it, which anyone
// may write, with its first record.
func (s *System) SetUpMilestone() {
	s.t.Helper()

	copies := map[string][]string{
		"mbxa.for":    {"ALICE"},
		"hello.pli":   {"BOB"},
		"mbxb.for":    {"BOB"},
		"spin.mar":    {"CAROL"},
		"greet.mar":   {"DAVE"},
		"append.com":  MilestoneUsers,
		"waitfor.com": MilestoneUsers,
	}

	for name, users := range copies {
		data, err := os.ReadFile(filepath.Join(milestoneDir(), name))
		if err != nil {
			s.t.Fatal(err)
		}

		lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")

		for _, u := range users {
			s.WriteFile("DUA1:["+u+"]"+strings.ToUpper(name), lines...)
		}
	}

	for _, cmd := range []string{
		"CREATE/DIRECTORY DUA1:[SHARED]",
		"SET SECURITY/PROTECTION=(S:RWE,O:RWE,G:RWE,W:RWE) DUA1:[000000]SHARED.DIR",
	} {
		if out := s.Dispatch(cmd); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			s.t.Fatalf("%s: %s", cmd, out)
		}
	}

	s.WriteFile("DUA1:[SHARED]LOG.DAT", milestoneFirstRecord)
	s.Dispatch("SET SECURITY/PROTECTION=(S:RWED,O:RWED,G:RWED,W:RWED) DUA1:[SHARED]LOG.DAT")
}

// milestoneFirstRecord is the shared file's first record.
const milestoneFirstRecord = "THE MILESTONE'S SHARED FILE"

// CheckMilestoneSession holds one user's transcript (with its carriage
// returns taken out) to what the user did: their programs' output, no
// error or warning message, and, for each user but DAVE, who logged out
// before it, the operator's broadcast and the shutdown's notice.
func CheckMilestoneSession(t testing.TB, user, text string) {
	t.Helper()

	wants := milestoneWants[user]
	if user != "DAVE" {
		wants = append(append([]string(nil), wants...), "THE SYSTEM IS GOING DOWN", corevms.ShutdownNotice)
	}

	for _, w := range wants {
		if !strings.Contains(text, w) {
			t.Errorf("%s's transcript has no %q:\n%s", user, w, text)
		}
	}

	for _, bad := range []string{"-E-", "-F-", "-W-"} {
		if strings.Contains(text, bad) {
			t.Errorf("%s's transcript has a message (%s):\n%s", user, bad, text)
		}
	}
}

// CheckMilestoneConsole holds the console session's transcript to what
// the operator did.
func CheckMilestoneConsole(t testing.TB, text string) {
	t.Helper()

	for _, w := range milestoneConsoleWants {
		if !strings.Contains(text, w) {
			t.Errorf("the console's transcript has no %q:\n%s", w, text)
		}
	}
}

// CheckMilestoneSystem checks what the milestone leaves, after the
// shutdown: DAVE's RAM disk gone with his logout; the shared file's
// first record and each user's 20, every one whole and none twice; the
// scratch volume's structure; and process 1 alone.
func (s *System) CheckMilestoneSystem() {
	s.t.Helper()

	if s.C.RTL.Mounts.IsMemory("MDA5") {
		s.t.Error("DAVE's RAM disk MDA5 is still defined after his logout")
	}

	out := s.Dispatch("TYPE DUA1:[SHARED]LOG.DAT")
	records := strings.Split(strings.TrimRight(out, "\n"), "\n")

	if records[0] != milestoneFirstRecord {
		s.t.Errorf("LOG.DAT doesn't start with its first record:\n%s", out)
	} else {
		got := append([]string(nil), records[1:]...)
		sort.Strings(got)

		var want []string

		for _, name := range MilestoneUsers {
			for i := 1; i <= 20; i++ {
				want = append(want, name+" "+string(rune('0'+i/10))+string(rune('0'+i%10)))
			}
		}

		sort.Strings(want)

		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			s.t.Errorf("LOG.DAT's records after the first:\n%s\nwant each user's 20 once", strings.Join(records[1:], "\n"))
		}
	}

	if problems, err := s.C.RTL.Mounts.VerifyVolume("DUA1"); err != nil || len(problems) != 0 {
		s.t.Errorf("DUA1's structure: %v %q", err, problems)
	}

	if left := s.C.RTL.System.Processes(); len(left) != 1 {
		s.t.Errorf("%d processes are left after the shutdown, want process 1 alone", len(left))
	}
}
