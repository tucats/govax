package multitest_test

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// The multiuser program's milestone, on virtual lines
// (docs/planning/PHASE-151 - multiuser close-out.md, subtask 2; the
// programs and procedures are testdata/mu151/milestone, whose README
// says what each does). Four users log in at once, as different
// accounts: each compiles, links, and runs a program; ALICE and BOB
// exchange messages through two mailboxes; all four append to one
// shared file under record locks; CAROL runs a CPU-bound image while
// DAVE types a command, which comes back before her quantum ends; DAVE mounts
// a private volume, which is gone when he logs out; and the operator, at
// the console, broadcasts a message, lists the users, and shuts the
// system down. Each session's output, the shared file, and the scratch
// volume's structure are checked.

// milestoneDir holds the milestone's programs and procedures.
var milestoneDir = filepath.Join("..", "..", "testdata", "mu151", "milestone")

// dave is the milestone's fourth user.
var dave = corevms.UserAccount{Name: "DAVE", UIC: 0o200<<16 | 0o4}

// milestoneQuantum is the scheduler's quantum, in instructions, that
// multitest.New sets (vax.process.quantum).
const milestoneQuantum = 100_000

// milestoneFiles copies the milestone's files to the users' homes on
// DUA1: name is the file in testdata/mu151/milestone, and users the
// accounts that get a copy.
func milestoneFiles(t *testing.T, s *multitest.System) {
	t.Helper()

	copies := map[string][]string{
		"mbxa.for":    {"ALICE"},
		"hello.pli":   {"BOB"},
		"mbxb.for":    {"BOB"},
		"spin.mar":    {"CAROL"},
		"greet.mar":   {"DAVE"},
		"append.com":  {"ALICE", "BOB", "CAROL", "DAVE"},
		"waitfor.com": {"ALICE", "BOB", "CAROL", "DAVE"},
	}

	for name, users := range copies {
		data, err := os.ReadFile(filepath.Join(milestoneDir, name))
		if err != nil {
			t.Fatal(err)
		}

		lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")

		for _, u := range users {
			s.WriteFile("DUA1:["+u+"]"+strings.ToUpper(name), lines...)
		}
	}

	// The shared directory, where anyone may make a file, and the shared
	// file, which anyone may write: it starts with one record.
	for _, cmd := range []string{
		"CREATE/DIRECTORY DUA1:[SHARED]",
		"SET SECURITY/PROTECTION=(S:RWE,O:RWE,G:RWE,W:RWE) DUA1:[000000]SHARED.DIR",
	} {
		if out := s.Dispatch(cmd); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Fatalf("%s: %s", cmd, out)
		}
	}

	s.WriteFile("DUA1:[SHARED]LOG.DAT", "THE MILESTONE'S SHARED FILE")
	s.Dispatch("SET SECURITY/PROTECTION=(S:RWED,O:RWED,G:RWED,W:RWED) DUA1:[SHARED]LOG.DAT")
}

func TestMilestone(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{
		System:   true,
		Homes:    true,
		Accounts: []corevms.UserAccount{alice, bob, carol, dave},
		Budget:   90 * time.Second,
	})

	milestoneFiles(t, s)

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	lines := map[string]*multitest.Line{}

	for _, name := range []string{"ALICE", "BOB", "CAROL", "DAVE"} {
		l, err := s.Login(name)
		if err != nil {
			t.Fatal(err)
		}

		lines[name] = l
	}

	a, b, c, d := lines["ALICE"], lines["BOB"], lines["CAROL"], lines["DAVE"]

	a.Type("FORTRAN MBXA", "LINK MBXA", "@APPEND", "RUN MBXA", `WRITE SYS$OUTPUT "ALICE DONE"`)

	b.Type("PLI HELLO", "LINK HELLO", "RUN HELLO", "FORTRAN MBXB", "LINK MBXB", "@APPEND",
		"@WAITFOR DUA1:[ALICE]MBX.RDY", "RUN MBXB",
		"OPEN/WRITE F DUA1:[SHARED]MAIL.DONE", "CLOSE F", `WRITE SYS$OUTPUT "BOB DONE"`)

	// CAROL's image starts once the mail is done and DAVE is ready for
	// it, so that nothing else computes while it runs.
	c.Type("MACRO SPIN", "LINK SPIN", "@APPEND",
		"@WAITFOR DUA1:[SHARED]MAIL.DONE DUA1:[SHARED]DAVE.READY",
		"RUN SPIN", `WRITE SYS$OUTPUT "CAROL DONE"`)

	d.Type("MACRO GREET", "LINK GREET", "RUN GREET", "@APPEND",
		"DEFINE/DEVICE MDA5 /MAXBLOCK=1000", "MOUNT MDA5: DAVEVOL",
		"COPY GREET.MAR MDA5:[000000]", "DIRECTORY MDA5:[000000]",
		"OPEN/WRITE F DUA1:[SHARED]DAVE.READY", "CLOSE F")

	// DAVE types SHOW TIME while CAROL's image runs, and the
	// instructions run from then until his next prompt are counted.
	// GOVAX_MILESTONE_DUMP set in the environment logs every transcript.
	var typedAt, doneAt int

	spinRunning := false
	engine := s.C.Engine

	d.TypeWhen(func() bool {
		if !d.Terminal().ReadArmed() || !strings.Contains(c.Transcript(), "SPIN STARTED") {
			return false
		}

		typedAt = engine.InstructionCount()

		return true
	}, "SHOW TIME")

	d.TypeWhen(func() bool {
		text := d.Transcript()

		i := strings.LastIndex(text, "$ SHOW TIME\n")
		if i < 0 || !d.Terminal().ReadArmed() || !strings.HasSuffix(text[i:], "\n$ ") {
			return false
		}

		doneAt = engine.InstructionCount()
		spinRunning = !strings.Contains(c.Transcript(), "SPIN DONE")

		return true
	}, "LOGOUT")

	// The operator acts once DAVE has logged out and the others are done.
	op.TypeWhen(func() bool {
		if !d.Env.Deleted {
			return false
		}

		for _, name := range []string{"ALICE", "BOB", "CAROL"} {
			l := lines[name]
			if !strings.Contains(l.Transcript(), name+" DONE\n") || !l.Terminal().ReadArmed() {
				return false
			}
		}

		return op.Terminal().ReadArmed()
	}, "SHOW DEVICE MDA5")
	op.Type(`REPLY/ALL "THE SYSTEM IS GOING DOWN"`, "SHOW USERS", "LOGOUT/SHUTDOWN")

	if err := s.Run(); err != nil {
		dumpMilestone(t, op, lines)
		t.Fatal(err)
	}

	if !s.C.RTL.System.ShutdownRequested() {
		dumpMilestone(t, op, lines)
		t.Fatal("no shutdown was asked for")
	}

	if err := s.ShutDown(op); err != nil {
		t.Fatal(err)
	}

	checkMilestoneSessions(t, op, lines)

	// DAVE's command came back promptly: his terminal read's boost let
	// him preempt CAROL's image, which was still running, and his DCL
	// went straight on to read his next command, all before her quantum
	// ended (D.3). The count is good to one burst of the system loop.
	if !spinRunning {
		t.Errorf("CAROL's SPIN was done before DAVE's SHOW TIME came back")
	}

	t.Logf("DAVE's SHOW TIME came back in %d instructions", doneAt-typedAt)

	if os.Getenv("GOVAX_MILESTONE_DUMP") != "" {
		dumpMilestone(t, op, lines)
	}

	if n := doneAt - typedAt; n >= milestoneQuantum {
		t.Errorf("DAVE's SHOW TIME took %d instructions to come back, a quantum (%d) or more", n, milestoneQuantum)
	}

	// DAVE's private volume went with his logout.
	if s.C.RTL.Mounts.IsMemory("MDA5") {
		t.Error("DAVE's RAM disk MDA5 is still defined after his logout")
	}

	checkSharedFile(t, s)

	if problems, err := s.C.RTL.Mounts.VerifyVolume("DUA1"); err != nil || len(problems) != 0 {
		t.Errorf("DUA1's structure: %v %q", err, problems)
	}

	if left := s.C.RTL.System.Processes(); len(left) != 1 {
		t.Errorf("%d processes are left after the shutdown, want process 1 alone", len(left))
	}
}

// checkMilestoneSessions holds each session's transcript to what its
// user did.
func checkMilestoneSessions(t *testing.T, op *multitest.Line, lines map[string]*multitest.Line) {
	t.Helper()

	want := map[string][]string{
		"ALICE": {"ALICE APPENDED 20\n", "ALICE GOT: HELLO FROM BOB\n", "ALICE DONE\n"},
		"BOB": {"BOB'S PROGRAM: SUM OF SQUARES", " 385\n", "BOB APPENDED 20\n",
			"BOB GOT: HELLO FROM ALICE\n", "BOB DONE\n"},
		"CAROL": {"CAROL APPENDED 20\n", "SPIN STARTED\nSPIN DONE\n", "CAROL DONE\n"},
		"DAVE":  {"DAVE'S PROGRAM RAN\n", "DAVE APPENDED 20\n", "GREET.MAR;1", "logged out at"},
	}

	for name, l := range lines {
		text := l.Transcript()

		for _, w := range want[name] {
			if !strings.Contains(text, w) {
				t.Errorf("%s's transcript has no %q:\n%s", name, w, text)
			}
		}

		for _, bad := range []string{"-E-", "-F-", "-W-"} {
			if strings.Contains(text, bad) {
				t.Errorf("%s's transcript has a message (%s):\n%s", name, bad, text)
			}
		}

		if name == "DAVE" {
			continue
		}

		// The others were logged in for the broadcast and the shutdown.
		for _, w := range []string{"THE SYSTEM IS GOING DOWN", corevms.ShutdownNotice} {
			if !strings.Contains(text, w) {
				t.Errorf("%s's transcript has no %q:\n%s", name, w, text)
			}
		}

		if !l.Env.Deleted || !l.Terminal().HungUp() {
			t.Errorf("%s: deleted %v, line hung up %v", name, l.Env.Deleted, l.Terminal().HungUp())
		}
	}

	got := op.Transcript()

	for _, w := range []string{
		"$ SHOW DEVICE MDA5\n%SYSTEM-W-NOSUCHDEV",
		"THE SYSTEM IS GOING DOWN",
		"Total number of users = 4,",
		"Shutting down VMS and logging out 4 users.",
	} {
		if !strings.Contains(got, w) {
			t.Errorf("the console's transcript has no %q:\n%s", w, got)
		}
	}
}

// checkSharedFile checks that DUA1:[SHARED]LOG.DAT has its first record
// and each user's 20, every one whole and none twice.
func checkSharedFile(t *testing.T, s *multitest.System) {
	t.Helper()

	out := s.Dispatch("TYPE DUA1:[SHARED]LOG.DAT")
	records := strings.Split(strings.TrimRight(out, "\n"), "\n")

	if len(records) == 0 || records[0] != "THE MILESTONE'S SHARED FILE" {
		t.Fatalf("LOG.DAT doesn't start with its first record:\n%s", out)
	}

	got := append([]string(nil), records[1:]...)
	sort.Strings(got)

	var want []string

	for _, name := range []string{"ALICE", "BOB", "CAROL", "DAVE"} {
		for i := 1; i <= 20; i++ {
			want = append(want, name+" "+twoDigits(i))
		}
	}

	sort.Strings(want)

	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("LOG.DAT's records after the first:\n%s\nwant each user's 20 once", strings.Join(records[1:], "\n"))
	}
}

// twoDigits is n as !2ZL formats it.
func twoDigits(n int) string {
	return string(rune('0'+n/10)) + string(rune('0'+n%10))
}

// dumpMilestone logs every session's transcript, for a run that failed.
func dumpMilestone(t *testing.T, op *multitest.Line, lines map[string]*multitest.Line) {
	t.Helper()

	t.Logf("the console:\n%s", op.Transcript())

	for _, name := range []string{"ALICE", "BOB", "CAROL", "DAVE"} {
		t.Logf("%s:\n%s", name, lines[name].Transcript())
	}
}
