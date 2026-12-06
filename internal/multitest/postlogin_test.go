package multitest_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// Logins posted from another goroutine, as the SSH listener posts them
// (docs/planning/PHASE-147 - SSH.md, Decision 7): the system loop serves
// them.

// postLogin posts a login for username on line from a goroutine of its
// own, and returns where its answer comes.
func postLogin(s *multitest.System, line corevms.Line, username string) <-chan error {
	answer := make(chan error, 1)

	// The System is taken here: s.C.RTL is whichever process's DCL runs.
	sys := s.C.RTL.System

	go func() { answer <- sys.PostLogin(line, username) }()

	return answer
}

// answered is a RunUntil condition: the answer has come, kept in *got.
func answered(answer <-chan error, got *error, done *bool) func() bool {
	return func() bool {
		if *done {
			return true
		}

		select {
		case err := <-answer:
			*got, *done = err, true
		default:
		}

		return *done
	}
}

func TestPostLogin(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{alice}})

	vl := corevms.NewDrivenVirtualLine("VT100", 80, 24)

	var (
		err  error
		done bool
	)

	if e := s.RunUntil(answered(postLogin(s, vl, "ALICE"), &err, &done)); e != nil {
		t.Fatal(e)
	}

	if err != nil {
		t.Fatalf("the login: %v", err)
	}

	// The session's DCL writes the welcome and reads its first command.
	if e := s.RunUntil(func() bool { return strings.Contains(vl.Output(), "$ ") }); e != nil {
		t.Fatalf("%v; the line has %q", e, vl.Output())
	}

	if !strings.Contains(vl.Output(), "Welcome to GOVAX") {
		t.Errorf("no welcome: %q", vl.Output())
	}

	if got := s.Dispatch(`SHOW USERS`); !strings.Contains(got, "ALICE") {
		t.Errorf("SHOW USERS:\n%s", got)
	}
}

func TestPostLoginRefused(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Limit: 1, Accounts: []corevms.UserAccount{alice, bob}})

	if _, err := s.Login("ALICE"); err != nil {
		t.Fatal(err)
	}

	var (
		err  error
		done bool
	)

	if e := s.RunUntil(answered(postLogin(s, corevms.NewDrivenVirtualLine("VT100", 80, 24), "BOB"), &err, &done)); e != nil {
		t.Fatal(e)
	}

	var refusal *corevms.LoginRefusal
	if !errors.As(err, &refusal) || refusal.Text != "%LOGIN-F-EXQUOTA, maximum number of users exceeded - try again later" {
		t.Errorf("a login past the limit: %v", err)
	}

	// A username the file lacks (removed after its password was checked).
	done = false

	if e := s.RunUntil(answered(postLogin(s, corevms.NewDrivenVirtualLine("VT100", 80, 24), "NOBODY"), &err, &done)); e != nil {
		t.Fatal(e)
	}

	if err == nil || !strings.HasPrefix(err.Error(), "%LOGIN-F-") {
		t.Errorf("an unknown user: %v", err)
	}
}

func TestCloseLogins(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{alice}})

	sys := s.C.RTL.System

	// A request waiting when the logins close is refused, and so is one
	// posted after.
	answer := postLogin(s, corevms.NewDrivenVirtualLine("VT100", 80, 24), "ALICE")

	for !hasRequest(sys) {
		// The goroutine has not posted yet.
	}

	sys.CloseLogins()

	if err := <-answer; err == nil || err.Error() != corevms.ShutdownNotice {
		t.Errorf("a waiting request: %v", err)
	}

	if err := sys.PostLogin(corevms.NewDrivenVirtualLine("VT100", 80, 24), "ALICE"); err == nil || err.Error() != corevms.ShutdownNotice {
		t.Errorf("a request after: %v", err)
	}
}

// hasRequest reports whether sys has a login request waiting.
func hasRequest(sys *corevms.System) bool { return sys.LoginRequestsWaiting() > 0 }

// noEchoLine is a driven virtual line whose far end wants no echo, as an
// SSH session without a pty.
type noEchoLine struct{ *corevms.DrivenVirtualLine }

func (noEchoLine) Echo() bool { return false }

func TestPostLoginNoEcho(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{alice}})

	vl := corevms.NewDrivenVirtualLine("VT100", 80, 24)

	var (
		err  error
		done bool
	)

	if e := s.RunUntil(answered(postLogin(s, noEchoLine{vl}, "ALICE"), &err, &done)); e != nil || err != nil {
		t.Fatal(e, err)
	}

	if e := s.RunUntil(func() bool { return strings.HasSuffix(vl.Output(), "$ ") }); e != nil {
		t.Fatalf("%v; the line has %q", e, vl.Output())
	}

	vl.TakeOutput()
	vl.Feed("SHOW TIME\r")

	if e := s.RunUntil(func() bool { return strings.HasSuffix(vl.Output(), "$ ") }); e != nil {
		t.Fatalf("%v; the line has %q", e, vl.Output())
	}

	if got := vl.Output(); strings.Contains(got, "SHOW TIME") {
		t.Errorf("the command was echoed: %q", got)
	}
}
