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
// reports it, and a login past it is refused with LOGIN-F-EXQUOTA, the
// console's process not counted.
func TestInteractiveLimit(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Limit: 2, Accounts: []corevms.UserAccount{alice, bob}})

	if got := s.Dispatch(`WRITE SYS$OUTPUT F$GETSYI("IJOBLIM")`); got != "2\n" {
		t.Errorf("IJOBLIM %q, want 2", got)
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

// TestSingleUserIJOBLIM is F$GETSYI("IJOBLIM") with no limit set, as in
// single-user govax: the default, 8.
func TestSingleUserIJOBLIM(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{})

	if got := s.Dispatch(`WRITE SYS$OUTPUT F$GETSYI("IJOBLIM")`); got != "8\n" {
		t.Errorf("IJOBLIM %q, want 8", got)
	}
}
