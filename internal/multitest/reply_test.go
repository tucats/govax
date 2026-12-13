package multitest_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// TestReply: the operator's REPLY reaches other sessions' terminals
// (docs/planning/PHASE-150 - operators and users.md, Decision 6):
// /USERNAME a user's, /TERMINAL one terminal, there while a line is half
// typed, which is written again after the message and read whole; /ALL
// every terminal, /URGENT's header and bells. The operator is told who
// was reached; a user without OPER is refused, for her own terminal too;
// a terminal that disabled the class refuses the message, and the
// operator is told nothing of it.
func TestReply(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{alice, bob}})

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	b, err := s.Login("BOB")
	if err != nil {
		t.Fatal(err)
	}

	a.Type(`REPLY/USERNAME=ALICE "to myself"`, "SET BROADCAST=NOURGENT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	b.Feed(`WRITE SYS$OUTPUT "half`)

	bobs := b.Terminal().Device()
	op.Type(`REPLY/USERNAME=ALICE "for alice"`, `REPLY/TERMINAL=`+bobs+` "for bob"`,
		`REPLY/ALL/URGENT/BELL "for everyone"`)

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	b.Feed(" done\"\r")
	b.Type("LOGOUT")
	a.Type("LOGOUT")
	op.Type("LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s\n%s\n%s", err, op.Transcript(), a.Transcript(), b.Transcript())
	}

	as, bs, ops := a.Transcript(), b.Transcript(), op.Transcript()

	if !strings.Contains(as, "%OPCOM-F-NOOPER, operation requires OPER privilege\n") || strings.Contains(as, "\nto myself\n") {
		t.Errorf("ALICE's REPLY without OPER:\n%s", as)
	}

	if !strings.Contains(as, "\nReply received on ") || !strings.Contains(as, " from user SYSTEM at _") ||
		!strings.Contains(as, "\nfor alice\n") || strings.Contains(as, "for everyone") {
		t.Errorf("ALICE's terminal:\n%s", as)
	}

	if !strings.Contains(bs, "\nfor bob\n") || !strings.Contains(bs, "\nhalf done\n") {
		t.Errorf("BOB's terminal:\n%s", bs)
	}

	if !strings.Contains(bs, "\a*URGENT* message on ") || !strings.Contains(bs, "\nfor everyone\n") {
		t.Errorf("BOB's terminal, the urgent message:\n%q", bs)
	}

	// A blank row after the message, as VMS 7.1's (the opr150 probe's B09).
	if raw := b.RawOutput(); !strings.Contains(raw, "for bob\r\n\r\n\r\x00$ WRITE SYS$OUTPUT \"half") {
		t.Errorf("BOB's half-typed line wasn't written again after the message:\n%q", raw)
	}

	for _, want := range []string{
		"User ALICE has been notified on ",
		"Terminal _" + s.C.RTL.NodeName + "$" + bobs + ": has been notified.",
		"2 terminals have been notified on ",
	} {
		if !strings.Contains(ops, want) {
			t.Errorf("the operator's notices: want %q in\n%s", want, ops)
		}
	}
}
