package multitest_test

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// unitIdle reports what is wrong with unit as an idle unit, "" for
// nothing: it has no Terminal, no owner, and type 0.
func unitIdle(s *multitest.System, unit string) string {
	if s.C.RTL.System.Terminal(unit) != nil {
		return unit + " still has a Terminal"
	}

	got := s.Dispatch(fmt.Sprintf(`WRITE SYS$OUTPUT "[", F$GETDVI("%s","PID"), "] ", F$GETDVI("%s","DEVTYPE")`, unit, unit))
	if got != "[] 0\n" {
		return unit + "'s owner and type: " + got
	}

	return ""
}

// TestLogout is a session's LOGOUT: the brief report, or with /FULL the
// accounting, in VMS 7.1's layout (testdata/usr144/vax/terminal.log);
// then the job controller's part: the unit idle and free for the next
// login, and the line hung up.
func TestLogout(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Accounts: []corevms.UserAccount{alice, bob}})

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	b, err := s.Login("BOB")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("LOGOUT")
	b.Type("LOGOUT/FULL")

	if err := s.Run(); err != nil {
		t.Fatal(err)
	}

	brief := regexp.MustCompile(`\$ LOGOUT\n  ALICE        logged out at [ 123]\d-[A-Z]{3}-\d{4} \d\d:\d\d:\d\d\.\d\d\n$`)
	if got := a.Transcript(); !brief.MatchString(got) {
		t.Errorf("ALICE's LOGOUT:\n%q", got)
	}

	full := regexp.MustCompile(`(?s)\$ LOGOUT/FULL\n  BOB          logged out at .*\n\n  Accounting information:\n` +
		`  Buffered I/O count: +\d+ +Peak working set size: +\d+\n` +
		`  Direct I/O count: +\d+ +Peak page file size: +\d+\n` +
		`  Page faults: +\d+ +Mounted volumes: +\d+\n` +
		`  Charged CPU time: +\d+ \d\d:\d\d:\d\d\.\d\d +Elapsed time: +\d+ \d\d:\d\d:\d\d\.\d\d\n$`)
	if got := b.Transcript(); !full.MatchString(got) {
		t.Errorf("BOB's LOGOUT/FULL:\n%q", got)
	}

	for _, l := range []*multitest.Line{a, b} {
		if !l.Terminal().Line().(interface{ HungUp() bool }).HungUp() {
			t.Errorf("%s's line is still up", l.Terminal().Device())
		}
	}

	for _, unit := range []string{"TTA0", "TTA1"} {
		if msg := unitIdle(s, unit); msg != "" {
			t.Error(msg)
		}
	}

	if n := len(s.C.RTL.Processes()); n != 1 {
		t.Errorf("%d processes, want process 1 alone", n)
	}

	// The next login takes the first unit again.
	c, err := s.Login("BOB")
	if err != nil {
		t.Fatal(err)
	}

	if got := c.Terminal().Device(); got != "TTA0" {
		t.Errorf("the next login is on %s, want TTA0", got)
	}
}

// TestStopSession is a session's master stopped from the console: the
// process tree is deleted, the unit idle, and the line hung up, as at a
// logout, with no report.
func TestStopSession(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Accounts: []corevms.UserAccount{alice}})

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("SPAWN/NOWAIT/PROCESS=ALICE_SUB WAIT 1:0:0")

	if err := s.Run(); err != nil {
		t.Fatal(err)
	}

	if n := len(s.C.RTL.Processes()); n != 3 {
		t.Fatalf("%d processes, want process 1, ALICE and her subprocess", n)
	}

	if out := s.Dispatch(fmt.Sprintf("STOP/IDENTIFICATION=%08X", a.Env.Process.PID)); out != "" {
		t.Errorf("STOP: %s", out)
	}

	if err := s.Run(); err != nil {
		t.Fatal(err)
	}

	if n := len(s.C.RTL.Processes()); n != 1 {
		t.Errorf("%d processes after the STOP, want process 1 alone", n)
	}

	if msg := unitIdle(s, "TTA0"); msg != "" {
		t.Error(msg)
	}

	if got := a.Transcript(); strings.Contains(got, "logged out") {
		t.Errorf("a stopped session wrote a logout report:\n%s", got)
	}

	if !a.Terminal().Line().(interface{ HungUp() bool }).HungUp() {
		t.Error("the stopped session's line is still up")
	}
}
