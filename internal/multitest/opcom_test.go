package multitest_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// operAccount is CAROL, an account that may be an operator: OPER among
// its authorized privileges, turned on with SET PROCESS/PRIVILEGE.
func operAccount(t *testing.T) corevms.UserAccount {
	t.Helper()

	oper, ok := corevms.PrivilegeMask("OPER")
	if !ok {
		t.Fatal("no OPER privilege")
	}

	return corevms.UserAccount{Name: "CAROL", UIC: 0o200<<16 | 0o3, Privileges: oper}
}

// TestOpcomPerTerminal: OPCOM per terminal (docs/planning/PHASE-150 -
// operators and users.md, Decision 7). CAROL's REPLY/ENABLE=TAPES makes
// CAROL's terminal an operator terminal for TAPES, and OPCOM says so
// there; ALICE, without OPER, is answered "An illegal operator request
// was made". ALICE's REQUEST/TO=TAPES reaches CAROL's terminal and the
// console's, under VMS 7.1's banner, and not ALICE's own; ALICE's REQUEST
// to CENTRAL reaches the console's only. CAROL's enablement ends with the
// session: CAROL's next login's REPLY/STATUS is an illegal request.
func TestOpcomPerTerminal(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	carol := operAccount(t)
	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{alice, carol}})

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	c, err := s.Login("CAROL")
	if err != nil {
		t.Fatal(err)
	}

	c.Type("SET PROCESS/PRIVILEGE=OPER", "REPLY/ENABLE=TAPES")
	a.Type("REPLY/ENABLE")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s\n%s", err, a.Transcript(), c.Transcript())
	}

	a.Type(`REQUEST/TO=TAPES "mount tape 17"`, `REQUEST "for central"`)

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	c.Type("LOGOUT")
	op.Type("REPLY/STATUS")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s\n%s", err, c.Transcript(), op.Transcript())
	}

	again, err := s.Login("CAROL")
	if err != nil {
		t.Fatal(err)
	}

	again.Type("SET PROCESS/PRIVILEGE=OPER", "REPLY/STATUS", "LOGOUT")
	a.Type("LOGOUT")
	op.Type("LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, again.Transcript())
	}

	as, cs, ops := a.Transcript(), c.Transcript(), op.Transcript()
	carolDev, aliceDev := "_GOVAX$"+c.Terminal().Device()+":", "_GOVAX$"+a.Terminal().Device()+":"

	for _, want := range []string{
		"%%%%%%%%%%%  OPCOM  ",
		"  %%%%%%%%%%%\nOperator " + carolDev + " has been enabled, username CAROL\n",
		"\nOperator status for operator " + carolDev + "\nTAPES\n",
		"\nMessage from user ALICE on GOVAX\n" + aliceDev + ", mount tape 17\n",
	} {
		if !strings.Contains(cs, want) {
			t.Errorf("CAROL's terminal: want %q in\n%s", want, cs)
		}
	}

	if strings.Contains(cs, "for central") {
		t.Errorf("CAROL's terminal shows CENTRAL's message:\n%s", cs)
	}

	if !strings.Contains(as, "  %%%%%%%%%%%\n"+"An illegal operator request was made\n") ||
		strings.Contains(as, "mount tape 17\n") {
		t.Errorf("ALICE's terminal:\n%s", as)
	}

	for _, want := range []string{
		aliceDev + ", mount tape 17\n",
		aliceDev + ", for central\n",
		"\nOperator status for operator _GOVAX$OPA0:\nCENTRAL, PRINTER, TAPES, DISKS, DEVICES, CARDS, NETWORK, CLUSTER, SECURITY,\n",
	} {
		if !strings.Contains(ops, want) {
			t.Errorf("the console: want %q in\n%s", want, ops)
		}
	}

	// REPLY/STATUS at a terminal that isn't an operator's is an illegal
	// request, as VMS V7.1 answered it (testdata/mu151, case O03).
	if got := again.Transcript(); !strings.Contains(got, "\nAn illegal operator request was made\n") ||
		strings.Contains(got, "\nTAPES\n") {
		t.Errorf("CAROL's next session is still an operator:\n%s", got)
	}
}

// TestRequestReply: a REQUEST/REPLY answered by an operator at another
// terminal (Decision 8): the requester is told the operator has been
// notified, then REPLY/PENDING's answer and a second notice, then
// REPLY/TO's, which ends the REQUEST; the operator sees the request, and
// /TO's text and line, not /PENDING's.
func TestRequestReply(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	carol := operAccount(t)
	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{alice, carol}})

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	c, err := s.Login("CAROL")
	if err != nil {
		t.Fatal(err)
	}

	c.Type("SET PROCESS/PRIVILEGE=OPER", "REPLY/ENABLE=TAPES")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, c.Transcript())
	}

	a.Type(`REQUEST/REPLY/TO=TAPES "please answer"`)

	if err := s.RunUntil(func() bool { return strings.Contains(c.Transcript(), ", please answer") }); err != nil {
		t.Fatalf("%v\n%s", err, c.Transcript())
	}

	c.Type(`REPLY/PENDING=1 "wait a moment"`, `REPLY/TO=1 "done"`)

	if err := s.RunUntil(func() bool { return strings.Contains(a.Transcript(), "was completed by") }); err != nil {
		t.Fatalf("%v\n%s\n%s", err, a.Transcript(), c.Transcript())
	}

	a.Type(`WRITE SYS$OUTPUT "after"`, "LOGOUT")
	c.Type("LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s\n%s", err, a.Transcript(), c.Transcript())
	}

	as, cs := a.Transcript(), c.Transcript()
	carolDev := "_GOVAX$" + c.Terminal().Device() + ":"

	for _, want := range []string{
		"\n%OPCOM-S-OPRNOTIF, operator has been notified, waiting... ",
		"\n%OPCOM-S-OPREPLY, \nwait a moment\n",
		", request 1 is pending by operator " + carolDev + "\n\n%OPCOM-S-OPRNOTIF, ",
		"\n%OPCOM-S-OPREPLY, \ndone\n",
		", request 1 was completed by operator " + carolDev + "\n",
		"\nafter\n",
	} {
		if !strings.Contains(as, want) {
			t.Errorf("ALICE's terminal: want %q in\n%s", want, as)
		}
	}

	if !strings.Contains(cs, "\nRequest 1, from user ALICE on GOVAX\n") ||
		!strings.Contains(cs, "done\n") || !strings.Contains(cs, ", request 1 was completed by operator "+carolDev) ||
		strings.Contains(cs, "is pending by") {
		t.Errorf("CAROL's terminal:\n%s", cs)
	}
}

// TestRequestCancel: Ctrl/C while a REQUEST/REPLY waits asks for another
// message, and Ctrl/Z there cancels the request (Decision 8; the probe's
// O10): the operators are told "Request 1 was canceled", and so is the
// requester, after OPREPLY.
func TestRequestCancel(t *testing.T) {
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

	a.Type(`REQUEST/REPLY "cancel me"`)

	if err := s.RunUntil(func() bool { return strings.Contains(op.Transcript(), ", cancel me") }); err != nil {
		t.Fatalf("%v\n%s\n%s", err, a.Transcript(), op.Transcript())
	}

	a.Press("\x03")
	a.TypeWhen(func() bool { return strings.HasSuffix(a.RawOutput(), "REQUEST - Message? ") }, "more text")
	a.TypeWhen(func() bool { return strings.Contains(a.RawOutput(), "more text\r\n%OPCOM-S-OPRNOTIF") }, "\x03")
	a.TypeWhen(func() bool { return strings.Count(a.RawOutput(), "REQUEST - Message? ") == 2 }, "\x1a")

	if err := s.RunUntil(func() bool { return strings.Contains(a.Transcript(), "Request 1 was canceled") }); err != nil {
		t.Fatalf("%v\n%q\n%s", err, a.RawOutput(), op.Transcript())
	}

	a.Type("LOGOUT")
	op.Type("LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	as, ops := a.Transcript(), op.Transcript()

	for _, want := range []string{
		"\n%OPCOM-I-RQST_PROMPT, REQUEST - Enter message or cancel request with control/Z.\nREQUEST - Message? ",
		"\n%OPCOM-S-OPREPLY, \n%%%%%%%%%%%  OPCOM  ",
		"  %%%%%%%%%%%\nRequest 1 was canceled\n",
	} {
		if !strings.Contains(as, want) {
			t.Errorf("ALICE's terminal: want %q in\n%s", want, as)
		}
	}

	if !strings.Contains(ops, ", more text\n") || !strings.Contains(ops, "\nRequest 1 was canceled\n") {
		t.Errorf("the console:\n%s", ops)
	}
}

// TestOperatorLog: OPCOM writes each message to SYS$MANAGER:OPERATOR.LOG
// (Decision 7), begun by the first message; REPLY/LOG closes it, with
// A.11's messages, and begins a new version, whose status names it.
func TestOperatorLog(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	// The harness's system volume isn't mounted: SYS$MANAGER is moved to
	// its scratch volume, before OPCOM's first message.
	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: []corevms.UserAccount{alice}})

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	op.Type("DEFINE/SYSTEM/EXECUTIVE_MODE SYS$MANAGER DUA1:[000000]", `REQUEST "for the log"`, "REPLY/LOG", "TYPE SYS$MANAGER:OPERATOR.LOG;-1",
		"REPLY/NOLOG", `REQUEST "not logged"`, "TYPE SYS$MANAGER:OPERATOR.LOG", "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	got := op.Transcript()

	for _, want := range []string{
		"\nLogfile was closed by operator _GOVAX$OPA0:\nLogfile was GOVAX::",
		"\nLogfile has been initialized by operator _GOVAX$OPA0:\nLogfile is GOVAX::",
		"OPERATOR.LOG;2\n",
		"\nOperator status for operator GOVAX::",
		// The first version, typed.
		"$ TYPE SYS$MANAGER:OPERATOR.LOG;-1\n%%%%%%%%%%%  OPCOM  ",
		"_GOVAX$OPA0:, for the log\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("want %q in\n%s", want, got)
		}
	}

	// The second version has REPLY/LOG's status and REPLY/NOLOG's
	// closing, and nothing after.
	_, second, _ := strings.Cut(got, "$ TYPE SYS$MANAGER:OPERATOR.LOG\n")
	if !strings.Contains(second, "Logfile was closed by operator") || strings.Contains(second, "not logged") {
		t.Errorf("the second version:\n%s", second)
	}
}
