package multitest_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// remoteRefusals are the commands that run a host program at the host's
// terminal (docs/planning/PHASE-146 - commands in Go.md, Decision 6), and
// the name each refusal at a remote terminal gives.
var remoteRefusals = []struct{ command, name string }{
	{"EDIT/HOST ONE.TXT", "EDIT"},
	{"SPAWN/HOST true", "SPAWN/HOST"},
	{"SPAWN/HOST/NOWAIT true", "SPAWN/HOST"},
}

// TestRemoteHostRefusals: EDIT and SPAWN/HOST are refused with
// GOVAX-E-NOTREMOTE at a terminal that isn't the console's, whoever types
// them: SYSTEM, with SYSPRV, at a user's line too.
func TestRemoteHostRefusals(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: []corevms.UserAccount{alice}})
	s.WriteFile("DUA1:[ALICE]ONE.TXT", "ONE LINE")

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	sys, err := s.Login("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	for _, l := range []*multitest.Line{a, sys} {
		for _, rc := range remoteRefusals {
			l.Type(rc.command)
		}

		l.Type(`WRITE SYS$OUTPUT "STILL HERE"`, "LOGOUT")
	}

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s\n%s", err, a.Transcript(), sys.Transcript())
	}

	for _, l := range []*multitest.Line{a, sys} {
		got := l.Transcript()

		for _, rc := range remoteRefusals {
			_, after, ok := strings.Cut(got, "$ "+rc.command+"\n")
			if want := "%GOVAX-E-NOTREMOTE, " + rc.name + " is not available on a remote terminal\n"; !ok || !strings.HasPrefix(after, want) {
				t.Errorf("%s: want %q after it in:\n%s", rc.command, want, got)
			}
		}

		if !strings.Contains(got, "\nSTILL HERE\n") {
			t.Errorf("the session didn't go on:\n%s", got)
		}
	}
}

// TestMultiuserHostGate: a multiuser system turns the host's gate on
// (Decision 6), so at the console, where host programs may run, SPAWN/HOST
// and EDIT still need SYSPRV: the operator without it is refused both
// with SYSTEM-F-NOPRIV before anything runs.
func TestMultiuserHostGate(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true})

	if !s.C.RTL.System.HostRequiresSYSPRV {
		t.Fatal("the multiuser system's host gate is off")
	}

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	op.Type("SET PROCESS/PRIVILEGES=NOSYSPRV", "SPAWN/HOST true", "EDIT/HOST LOGIN.COM", `WRITE SYS$OUTPUT "STILL HERE"`, "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	got := op.Transcript()

	for _, command := range []string{"SPAWN/HOST true", "EDIT/HOST LOGIN.COM"} {
		_, after, ok := strings.Cut(got, "$ "+command+"\n")
		if !ok || !strings.HasPrefix(after, "%SYSTEM-F-NOPRIV") {
			t.Errorf("%s: want SYSTEM-F-NOPRIV after it in:\n%s", command, got)
		}
	}

	if strings.Contains(got, "NOTREMOTE") || !strings.Contains(got, "\nSTILL HERE\n") {
		t.Errorf("the operator's session:\n%s", got)
	}
}
