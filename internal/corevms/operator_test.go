package corevms

import (
	"slices"
	"strings"
	"testing"

	iodev "github.com/tucats/govax/internal/io"
)

// opcBuf builds a $SNDOPR message buffer: the request code, a 3-byte
// field, a longword, then the rest.
func opcBuf(code byte, field, long uint32, rest string) string {
	b := []byte{code, byte(field), byte(field >> 8), byte(field >> 16),
		byte(long), byte(long >> 8), byte(long >> 16), byte(long >> 24)}

	return string(b) + rest
}

// operatorFixture returns an Environment with a console terminal
// (TTA0, channel tch), a mailbox (channel mch), and its output.
func operatorFixture(t *testing.T) (*Environment, *strings.Builder, *arena, uint32, uint32) {
	t.Helper()

	env, _, a, tch := qioFixture(t, "")
	out := &strings.Builder{}
	env.setConsoleOut(out)
	_, mch := crembx(t, env, a, 0, 0, 0, "")

	return env, out, a, tch, mch
}

// lastMailboxMessage returns the newest message waiting in the mailbox
// on channel ch, or "".
func lastMailboxMessage(t *testing.T, env *Environment, ch uint32) string {
	t.Helper()

	m := mailboxOn(t, env, ch)
	if len(m.messages) == 0 {
		return ""
	}

	return m.messages[len(m.messages)-1].data
}

func TestSndopr_request(t *testing.T) {
	env, out, a, _, mch := operatorFixture(t)

	// A message: no reply wanted.
	wantR0(t, callLNM(t, env, serviceSysSndopr, a.desc(opcBuf(opcRqRqst, 1, 7, "Hello, operator"))), ssNormal)

	if s := out.String(); !strings.HasPrefix(s, "\a%%%%%%%%%%%  OPCOM  ") ||
		!strings.HasSuffix(s, "\nMessage from user SYSTEM on GOVAX\nHello, operator\n\n") {
		t.Errorf("message output %q", s)
	}

	// A request, with a reply mailbox: numbered and outstanding.
	out.Reset()
	wantR0(t, callLNM(t, env, serviceSysSndopr, a.desc(opcBuf(opcRqRqst, 8, 42, "Mount tape 17")), mch), ssNormal)

	if s := out.String(); !strings.Contains(s, "\nRequest 1, from user SYSTEM on GOVAX\nMount tape 17\n") {
		t.Errorf("request output %q", s)
	}

	if r := env.Operator.requests; len(r) != 1 || r[0].number != 1 || r[0].rqstid != 42 {
		t.Fatalf("requests %+v", r)
	}

	// Cancelled: withdrawn and announced. Cancel needs the mailbox.
	wantR0(t, callLNM(t, env, serviceSysSndopr, a.desc(opcBuf(opcRqCancel, 8, 42, ""))), ssBadParam)

	out.Reset()
	wantR0(t, callLNM(t, env, serviceSysSndopr, a.desc(opcBuf(opcRqCancel, 8, 42, "")), mch), ssNormal)

	if len(env.Operator.requests) != 0 || !strings.Contains(out.String(), "Request 1 was canceled") {
		t.Errorf("after cancel: %d requests, output %q", len(env.Operator.requests), out.String())
	}
}

func TestSndopr_replyAndNoOperator(t *testing.T) {
	env, out, a, _, mch := operatorFixture(t)

	wantR0(t, callLNM(t, env, serviceSysSndopr, a.desc(opcBuf(opcRqRqst, 1, 42, "Anyone?")), mch), ssNormal)

	// The operator replies to request 1 with status 0x8061 and text.
	reply := string([]byte{opcRqReply, 0, 0x61, 0x80, 1, 0, 0, 0, 0, 0, 4}) + "OPA0" + "Done"
	wantR0(t, callLNM(t, env, serviceSysSndopr, a.desc(reply)), ssNormal)

	name := "GOVAX$TTA0:"
	want := string([]byte{opcRqReply, 0, 0x61, 0x80, 42, 0, 0, 0, 0, 0, byte(len(name))}) + name + "Done"

	if got := lastMailboxMessage(t, env, mch); got != want {
		t.Errorf("reply %q\nwant  %q", got, want)
	}

	if len(env.Operator.requests) != 0 {
		t.Error("the answered request should be gone")
	}

	// No class enabled: OPC$_NOPERATOR in the mailbox, nothing shown.
	env.Operator.console = 0

	out.Reset()
	wantR0(t, callLNM(t, env, serviceSysSndopr, a.desc(opcBuf(opcRqRqst, 1, 43, "Hello?")), mch), ssNormal)

	if got := lastMailboxMessage(t, env, mch); len(got) < 8 || got[2] != 0x61 || got[3] != 0x80 || got[4] != 43 {
		t.Errorf("no-operator reply %q", got)
	}

	if out.Len() != 0 || len(env.Operator.requests) != 0 {
		t.Errorf("output %q, %d requests; want neither", out.String(), len(env.Operator.requests))
	}
}

func TestSndopr_operatorFunctions(t *testing.T) {
	env, out, a, _, _ := operatorFixture(t)

	// Disable TAPES and DISKS: OPCOM answers with the status.
	wantR0(t, callLNM(t, env, serviceSysSndopr, a.desc(opcBuf(opcRqTerme, 0, 0xC, ""))), ssNormal)

	if s := out.String(); env.Operator.console != defaultOperatorClasses&^0xC ||
		!strings.Contains(s, "Operator status for operator _GOVAX$TTA0:\nCENTRAL, PRINTER, DEVICES,") || strings.Contains(s, "TAPES") {
		t.Errorf("enabled %#x, output %q", env.Operator.console, s)
	}

	out.Reset()
	wantR0(t, callLNM(t, env, serviceSysSndopr, a.desc(opcBuf(opcRqStatus, 0, 0, ""))), ssNormal)

	if s := out.String(); !strings.Contains(s, "Operator status for operator _GOVAX$TTA0:\nCENTRAL, PRINTER, DEVICES,") || strings.Contains(s, "TAPES") {
		t.Errorf("status output %q", s)
	}

	wantR0(t, callLNM(t, env, serviceSysSndopr, a.desc(opcBuf(opcRqTerme, 1, 0x4, ""))), ssNormal)

	if env.Operator.console&0x4 == 0 {
		t.Error("TAPES should be enabled again")
	}

	// Disabled for every class: OPCOM says so, and no more.
	out.Reset()
	wantR0(t, callLNM(t, env, serviceSysSndopr, a.desc(opcBuf(opcRqTerme, 0, allOperatorClasses, ""))), ssNormal)

	if s := out.String(); !strings.Contains(s, "Operator _GOVAX$TTA0: has been disabled, username SYSTEM\n") || strings.Contains(s, "status") {
		t.Errorf("disabled output %q", s)
	}

	// Enabled again: OPCOM says so, then the status.
	out.Reset()
	wantR0(t, callLNM(t, env, serviceSysSndopr, a.desc(opcBuf(opcRqTerme, 1, defaultOperatorClasses, ""))), ssNormal)

	if s := out.String(); !strings.Contains(s, "has been enabled, username SYSTEM\n") || !strings.Contains(s, "Operator status for operator") {
		t.Errorf("enabled output %q", s)
	}

	// No system volume, so no log can be begun.
	out.Reset()
	wantR0(t, callLNM(t, env, serviceSysSndopr, a.desc(opcBuf(opcRqLogi, 0, 0, ""))), ssNormal)

	if !strings.Contains(out.String(), "Logfile could not be initialized by operator _GOVAX$TTA0:") {
		t.Errorf("log file output %q", out.String())
	}

	// Without OPER, the operator functions are refused; requests aren't.
	env.Process.CurrentPrivileges &^= privOPER

	for _, code := range []byte{opcRqTerme, opcRqStatus, opcRqLogi, opcRqReply} {
		wantR0(t, callLNM(t, env, serviceSysSndopr, a.desc(opcBuf(code, 0, 0, "xx"))), ssNoPriv)
	}

	wantR0(t, callLNM(t, env, serviceSysSndopr, a.desc(opcBuf(opcRqRqst, 1, 0, "hi"))), ssNormal)
}

func TestSndopr_errors(t *testing.T) {
	env, _, a, tch, _ := operatorFixture(t)

	wantR0(t, callLNM(t, env, serviceSysSndopr, a.desc("")), ssBadParam)
	wantR0(t, callLNM(t, env, serviceSysSndopr, a.desc(strings.Repeat("x", 987))), ssBadParam)
	wantR0(t, callLNM(t, env, serviceSysSndopr, a.desc(opcBuf(99, 0, 0, ""))), ssBadParam)
	wantR0(t, callLNM(t, env, serviceSysSndopr, a.desc(string([]byte{opcRqRqst, 1}))), ssBadParam)
	wantR0(t, callLNM(t, env, serviceSysSndopr, badAddr), ssAccVio)
	wantR0(t, callLNM(t, env, serviceSysSndopr, a.desc(opcBuf(opcRqRqst, 1, 0, "x")), tch), ssDevNotMbx)
	wantR0(t, callLNM(t, env, serviceSysSndopr, a.desc(opcBuf(opcRqRqst, 1, 0, "x")), 999), ssNoPriv)
}

func TestBrkthru(t *testing.T) {
	env, out, a, _, _ := operatorFixture(t)
	iosb := a.alloc(8)
	msg := a.desc("System going down")

	// To the caller's terminal, default carriage control: flag, IOSB,
	// AST.
	wantR0(t, callLNM(t, env, serviceSysBrkthru, 5, msg, 0, 0, iosb, 0, 0, 0, 0, 0x5000, 9), ssNormal)

	if out.String() != "System going down\n" {
		t.Errorf("output %q", out.String())
	}

	if st, n, info := readIOSB(a, iosb); st != ssNormal || n != 1 || info != 0 {
		t.Errorf("IOSB %#x, %d, %#x; want SS$_NORMAL, 1 terminal", st, n, info)
	}

	if !flagSet(env, 5) || env.PendingASTs() != 1 {
		t.Error("the event flag and AST")
	}

	// A named terminal, carriage control "0" (two new lines).
	out.Reset()
	wantR0(t, callLNM(t, env, serviceSysBrkthruw, 0, msg, a.desc("TTA0:"), brkDevice, 0, '0'), ssNormal)

	if out.String() != "\nSystem going down\n" {
		t.Errorf("output %q", out.String())
	}

	// A user: SYSTEM is logged in here; nobody else is.
	out.Reset()
	wantR0(t, callLNM(t, env, serviceSysBrkthru, 0, msg, a.desc("SYSTEM"), brkUsername, iosb), ssNormal)
	wantR0(t, callLNM(t, env, serviceSysBrkthru, 0, msg, a.desc("GUEST"), brkUsername, iosb), ssNormal)

	if _, n, _ := readIOSB(a, iosb); n != 0 || strings.Count(out.String(), "System going down") != 1 {
		t.Errorf("GUEST: %d terminals, output %q", n, out.String())
	}

	// Every terminal: the console takes it, and TTA1, a terminal device
	// with no line, is counted as refusing it (the IOSB's fourth word).
	defineTestDevice(env, "TTA1", iodev.DeviceClassTT)
	wantR0(t, callLNM(t, env, serviceSysBrkthru, 0, msg, 0, brkAllTerms, iosb), ssNormal)

	if _, n, info := readIOSB(a, iosb); n != 1 || info>>16 != 1 {
		t.Errorf("all terminals: %d sent, %d refused; want 1 and 1", n, info>>16)
	}
}

func TestBrkthru_errors(t *testing.T) {
	env, _, a, _, _ := operatorFixture(t) //nolint:dogsled
	msg := a.desc("x")
	p := env.Process

	wantR0(t, callLNM(t, env, serviceSysBrkthru, 0, msg, a.desc("NOSUCH0:"), brkDevice), ssNoSuchDev)
	wantR0(t, callLNM(t, env, serviceSysBrkthru, 0, msg, a.desc("MBA1:"), brkDevice), ssNoSuchDev) // not a terminal
	wantR0(t, callLNM(t, env, serviceSysBrkthru, 0, msg, 0, brkDevice), ssAccVio)
	wantR0(t, callLNM(t, env, serviceSysBrkthru, 0, msg, 0, 9), ssBadParam)
	wantR0(t, callLNM(t, env, serviceSysBrkthru, 0, msg, 0, 0, 0, 0, 0, 64), ssBadParam)   // reqid
	wantR0(t, callLNM(t, env, serviceSysBrkthru, 0, msg, 0, 0, 0, 0, 0, 0, 3), ssBadParam) // timout
	wantR0(t, callLNM(t, env, serviceSysBrkthru, 0, a.desc(strings.Repeat("x", 16351))), ssBadParam)
	wantR0(t, callLNM(t, env, serviceSysBrkthru, 0, badAddr), ssAccVio)
	wantR0(t, callLNM(t, env, serviceSysBrkthru, 0, msg, 0, 0, badAddr), ssAccVio)

	p.CurrentPrivileges &^= privOPER | privWORLD

	wantR0(t, callLNM(t, env, serviceSysBrkthru, 0, msg, 0, brkAllUsers), ssNoOper)
	wantR0(t, callLNM(t, env, serviceSysBrkthru, 0, msg, 0, brkAllTerms), ssNoOper)
	// The caller's own user needs nothing; another needs OPER, not WORLD
	// (testdata/priv94's cases 257 to 259).
	wantR0(t, callLNM(t, env, serviceSysBrkthru, 0, msg, a.desc("SYSTEM"), brkUsername), ssNormal)
	wantR0(t, callLNM(t, env, serviceSysBrkthru, 0, msg, a.desc("OTHER"), brkUsername), ssNoOper)
}

// TestSecurityAlarm: an alarm the SSH listener posts is sent, at the
// machine's next look, as AUDIT$SERVER's OPCOM message to the operators
// enabled for SECURITY (docs/planning/PHASE-150 - operators and
// users.md, Decision 13); none are enabled for it, none sees it.
func TestSecurityAlarm(t *testing.T) {
	env, out, _, _, _ := operatorFixture(t)
	sys := env.System

	sys.PostSecurityAlarm("Network breakin detection", "alice", "192.0.2.7")
	sys.serviceLogins()

	s := out.String()

	for _, want := range []string{
		"  %%%%%%%%%%%\nMessage from user AUDIT$SERVER on GOVAX\n",
		"\nSecurity alarm (SECURITY) and security audit (SECURITY) on GOVAX, system id: 0\n",
		"\nAuditable event:          Network breakin detection\n",
		"\nEvent time:               ",
		"\nUsername:                 ALICE\n",
		"\nRemote address:           192.0.2.7\n",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("want %q in %q", want, s)
		}
	}

	out.Reset()
	env.Operator.console &^= opcClassSecurity
	sys.PostSecurityAlarm("Network breakin detection", "", "192.0.2.7")
	sys.serviceLogins()

	if out.Len() != 0 {
		t.Errorf("SECURITY disabled: %q", out.String())
	}
}

// TestOpcomLines: a message's lines as OPCOM sends them (docs/SECURITY.md,
// finding S6-1). A line feed is a line break, a carriage return before it
// is dropped, a tab is a space, and every other control character, of the
// C0 set, DEL, or the C1 set, is "?". The characters above the C1 set
// (the terminal's national ones) stay.
func TestOpcomLines(t *testing.T) {
	for _, c := range []struct {
		in   []string
		want []string
	}{
		{[]string{"Message from user ALICE on GOVAX", "plain text"}, []string{"Message from user ALICE on GOVAX", "plain text"}},
		{[]string{"Please mount volume A in device _GOVAX$MUA0:\nthe comment"}, []string{"Please mount volume A in device _GOVAX$MUA0:", "the comment"}},
		{[]string{"a\r\nb\rc\r"}, []string{"a", "b?c"}},
		{[]string{"\x1b[2J\a\x00\x7f\x9b31m\x80\x9f"}, []string{"?[2J????31m??"}},
		{[]string{"tab\there, caf\xe9 \xa0\xff"}, []string{"tab here, caf\xe9 \xa0\xff"}},
		{[]string{""}, []string{""}},
		{nil, []string{}},
	} {
		if got := opcomLines(c.in); !slices.Equal(got, c.want) {
			t.Errorf("opcomLines(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// TestSndopr_controlCharacters: a request's text reaches the console with
// its control characters replaced, and so does the copy that a later
// REPLY/STATUS would show (the request's lines).
func TestSndopr_controlCharacters(t *testing.T) {
	env, out, a, _, mch := operatorFixture(t)

	wantR0(t, callLNM(t, env, serviceSysSndopr, a.desc(opcBuf(opcRqRqst, 1, 7, "\x1b[2Jcleared\r\nforged"))), ssNormal)
	wantR0(t, callLNM(t, env, serviceSysSndopr, a.desc(opcBuf(opcRqRqst, 8, 42, "\x9b31mMount tape 17")), mch), ssNormal)

	s := out.String()
	if !strings.Contains(s, "\n?[2Jcleared\nforged\n\n") || !strings.Contains(s, "\n?31mMount tape 17\n") {
		t.Errorf("the messages: %q", s)
	}

	// OPCOM's own BEL, before each banner, is the only control character
	// but the line ends.
	if rest := strings.NewReplacer("\a%%%%%%%%%%%", "", "\n", "", "\r", "").Replace(s); strings.ContainsFunc(rest, func(c rune) bool {
		return c < ' ' || c == 0x7F || c == 0x9B
	}) {
		t.Errorf("a control character reached the console: %q", s)
	}
}
