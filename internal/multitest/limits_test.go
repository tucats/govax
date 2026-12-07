package multitest_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/uaf"
)

// loginRefusal is the message a refused login's error carries.
func loginRefusal(t *testing.T, err error) string {
	t.Helper()

	var le *corevms.LoginError
	if !errors.As(err, &le) {
		t.Fatalf("not a login refusal: %v", err)
	}

	return le.Error()
}

// TestInteractiveLimit is the interactive limit: F$GETSYI("IJOBLIM")
// reports it, one more than the units, since it counts the console's
// login (docs/planning/PHASE-150 - operators and users.md, Decision 9),
// and a login past it is refused with LOGIN-F-EXQUOTA.
func TestInteractiveLimit(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Limit: 2, Accounts: []corevms.UserAccount{alice, bob}})

	if got := s.Dispatch(`WRITE SYS$OUTPUT F$GETSYI("IJOBLIM")`); got != "3\n" {
		t.Errorf("IJOBLIM %q, want 3", got)
	}

	for _, user := range []string{"ALICE", "BOB"} {
		if _, err := s.Login(user); err != nil {
			t.Fatalf("login %s: %v", user, err)
		}
	}

	_, err := s.Login("ALICE")
	if got := loginRefusal(t, err); got != "LOGIN-F-EXQUOTA, maximum number of users exceeded - try again later" {
		t.Errorf("a third login: %s", got)
	}
}

// TestJobLimits is the account's MAXJOBS and MAXACCTJOBS: a login that
// would pass either is refused, USEREXC or ACNTEXC.
func TestJobLimits(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	carol := corevms.UserAccount{Name: "CAROL", UIC: 0o200<<16 | 0o3}

	s := multitest.New(t, multitest.Options{Accounts: []corevms.UserAccount{alice, bob, carol}})

	if err := s.C.RTL.System.UpdateAuthorization(func(f *uaf.File) error {
		r, _ := f.Find("ALICE")
		r.Quotas.MAXJOBS = 1

		for _, name := range []string{"BOB", "CAROL"} {
			r, _ := f.Find(name)
			r.Account = "SHARED"
			r.Quotas.MAXACCTJOBS = 1
		}

		return nil
	}); err != nil {
		t.Fatal(err)
	}

	for _, user := range []string{"ALICE", "BOB"} {
		if _, err := s.Login(user); err != nil {
			t.Fatalf("login %s: %v", user, err)
		}
	}

	_, err := s.Login("ALICE")
	if got := loginRefusal(t, err); got != "LOGIN-F-USEREXC, you are at maximum allowed processes for your user name" {
		t.Errorf("ALICE's second login: %s", got)
	}

	_, err = s.Login("CAROL")
	if got := loginRefusal(t, err); got != "LOGIN-F-ACNTEXC, you are at maximum allowed processes for your account name" {
		t.Errorf("CAROL's login beside BOB: %s", got)
	}
}

// TestNoSlot is a login when the S0 pool has no room for another
// process: $CREPRC's SS$_NOSLOT, and nothing left behind, the unit free
// again.
func TestNoSlot(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Limit: 255, Accounts: []corevms.UserAccount{alice}})

	var err error

	for range 254 {
		if _, err = s.Login("ALICE"); err != nil {
			break
		}
	}

	if err == nil || !strings.Contains(err.Error(), "SYSTEM-F-NOSLOT, no PCB available") {
		t.Fatalf("logins until there was no room: %v", err)
	}

	sys := s.C.RTL.System
	n := len(s.C.RTL.Processes()) - 1

	if unit := sys.Units()[n]; sys.Terminal(unit) != nil {
		t.Errorf("the refused login left its unit %s a Terminal", unit)
	}

	if got := s.Dispatch(`WRITE SYS$OUTPUT "[", F$GETDVI("` + sys.Units()[n] + `","PID"), "]"`); got != "[]\n" {
		t.Errorf("the refused login's unit has an owner: %s", got)
	}
}

// TestSingleUserIJOBLIM is F$GETSYI("IJOBLIM") with no limit set: one
// more than the default units, 9.
func TestSingleUserIJOBLIM(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{})

	if got := s.Dispatch(`WRITE SYS$OUTPUT F$GETSYI("IJOBLIM")`); got != "9\n" {
		t.Errorf("IJOBLIM %q, want 9", got)
	}
}

// TestSetLogins: SET LOGINS (docs/planning/PHASE-150 - operators and
// users.md, Decision 9). Each form writes INTSET with the limit and the
// interactive jobs, the console's counted; setting the limit needs OPER
// (SYSTEM-F-NOOPER); at 0 a login is LOGIN-F-LOGDISABL, at the count
// LOGIN-F-EXQUOTA, and an account with OPER authorized is let in either
// way. F$GETSYI("IJOBLIM") follows the limit, and $STATUS is the
// message's condition, inhibited.
func TestSetLogins(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	carol := operAccount(t)
	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{alice, bob, carol}})

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	op.Type("SET LOGINS", `WRITE SYS$OUTPUT F$FAO("!XL", $STATUS)`)
	a.Type("SET LOGINS/INTERACTIVE=5", "SET LOGINS/INTERACTIVE")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s\n%s", err, op.Transcript(), a.Transcript())
	}

	op.Type("SET LOGINS/INTERACTIVE=0", `WRITE SYS$OUTPUT F$GETSYI("IJOBLIM")`)

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	_, err = s.Login("BOB")
	if err == nil {
		t.Fatalf("BOB logged in at 0:\n%s", op.Transcript())
	}

	if got := loginRefusal(t, err); got != "LOGIN-F-LOGDISABL, logins are currently disabled - try again later" {
		t.Errorf("BOB's login at 0: %s", got)
	}

	if _, err := s.Login("CAROL"); err != nil {
		t.Errorf("CAROL, with OPER, at 0: %v", err)
	}

	op.Type("SET LOGINS/INTERACTIVE=3")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	_, err = s.Login("BOB")
	if got := loginRefusal(t, err); got != "LOGIN-F-EXQUOTA, maximum number of users exceeded - try again later" {
		t.Errorf("BOB's login at 3 of 3: %s", got)
	}

	op.Type("SET LOGINS/INTERACTIVE=4")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	if _, err := s.Login("BOB"); err != nil {
		t.Errorf("BOB's login at 3 of 4: %v", err)
	}

	ops, as := op.Transcript(), a.Transcript()

	for _, want := range []string{
		"$ SET LOGINS\n%SET-I-INTSET, login interactive limit = 9, current interactive value = 2\n",
		"\n107781BB\n",
		"$ SET LOGINS/INTERACTIVE=0\n%SET-I-INTSET, login interactive limit = 0, current interactive value = 2\n",
		"IJOBLIM\")\n0\n",
		"$ SET LOGINS/INTERACTIVE=3\n%SET-I-INTSET, login interactive limit = 3, current interactive value = 3\n",
	} {
		if !strings.Contains(ops, want) {
			t.Errorf("the console: want %q in\n%s", want, ops)
		}
	}

	for _, want := range []string{
		"$ SET LOGINS/INTERACTIVE=5\n%SYSTEM-F-NOOPER, operation requires OPER privilege\n",
		"$ SET LOGINS/INTERACTIVE\n%SET-I-INTSET, login interactive limit = 9, current interactive value = 2\n",
	} {
		if !strings.Contains(as, want) {
			t.Errorf("ALICE's terminal: want %q in\n%s", want, as)
		}
	}
}
