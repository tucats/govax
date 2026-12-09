package multitest_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// operatorRefusals are the operator's commands (docs/planning/PHASE-146 -
// commands in Go.md, Decision 7) as an ordinary user types them, and the
// name each refusal gives.
var operatorRefusals = []struct{ command, name string }{
	{"SET DEBUG CPU", "SET DEBUG"},
	{"SET DBG CPU", "SET DEBUG"},
	{`PRINT "SECRET"`, "PRINT"},
	{`ECHO "SECRET"`, "PRINT"},
	{"SET RADIX HEXADECIMAL", "SET RADIX"},
	{`SET EDITOR/COMMAND="vi"`, "SET EDITOR"},
}

// TestOperatorCommands: in a multiuser system the operator's commands are
// refused with GOVAX-E-NOTOPER in an ordinary user's session, which goes on,
// and work in the console session (Decision 8). The commands every user
// may give (SHOW DEBUG, SHOW RADIX, SHOW EDITOR, SET VERBOSE) work in both.
func TestOperatorCommands(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{alice}})

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	for _, rc := range operatorRefusals {
		a.Type(rc.command)
	}

	open := []string{"SHOW DEBUG", "SHOW RADIX", "SHOW EDITOR", "SET NOVERBOSE", "SET VERBOSE"}

	a.Type(open...)
	a.Type(`WRITE SYS$OUTPUT "STILL HERE"`, "LOGOUT")

	op.Type("SET RADIX HEXADECIMAL", `PRINT "THE OPERATOR"`, `ECHO "ECHOED"`, "SHOW RADIX")
	op.Type(open...)
	op.Type("LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s\n%s", err, op.Transcript(), a.Transcript())
	}

	got := a.Transcript()

	for _, rc := range operatorRefusals {
		_, after, ok := strings.Cut(got, "$ "+rc.command+"\n")
		if want := "%GOVAX-E-NOTOPER, " + rc.name + " is the operator's: give it at the console\n"; !ok || !strings.HasPrefix(after, want) {
			t.Errorf("%s: want %q after it in:\n%s", rc.command, want, got)
		}
	}

	if strings.Count(got, "%GOVAX-E-NOTOPER") != len(operatorRefusals) || !strings.Contains(got, "\nSTILL HERE\n") {
		t.Errorf("ALICE's session:\n%s", got)
	}

	if strings.Contains(got, "\nSECRET") {
		t.Errorf("ALICE's PRINT printed:\n%s", got)
	}

	ops := op.Transcript()
	if strings.Contains(ops, "NOTOPER") || !strings.Contains(ops, "\nTHE OPERATOR\n") || !strings.Contains(ops, "\nECHOED\n") {
		t.Errorf("the operator's session:\n%s", ops)
	}
}

// TestSessionVerbose: SET VERBOSE is each session's own in a multiuser
// system (Decision 7): ALICE's SET NOVERBOSE leaves the operator's PRINT
// printing, and the operator's own SET NOVERBOSE silences it.
func TestSessionVerbose(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{alice}})

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("SET NOVERBOSE", `WRITE SYS$OUTPUT "QUIET NOW"`, "LOGOUT")

	// The operator prints once ALICE has said she is quiet.
	op.Type("SHOW DEFAULT")
	op.TypeWhen(func() bool { return strings.Contains(a.Transcript(), "\nQUIET NOW\n") }, `PRINT "SHOWN"`)
	op.Type("SET NOVERBOSE", `PRINT "HIDDEN"`, "SET VERBOSE", `PRINT "SHOWN AGAIN"`, "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s\n%s", err, op.Transcript(), a.Transcript())
	}

	ops := op.Transcript()
	if !strings.Contains(ops, "\nSHOWN\n") || strings.Contains(ops, "\nHIDDEN\n") || !strings.Contains(ops, "\nSHOWN AGAIN\n") {
		t.Errorf("the operator's PRINTs:\n%s", ops)
	}
}
