package multitest_test

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// shutdownMinute is SHUTDOWN NODE's minute in these tests.
const shutdownMinute = 60 * time.Millisecond

// privilegeMask is the mask of the privileges named.
func privilegeMask(t *testing.T, names ...string) uint64 {
	t.Helper()

	var mask uint64

	for _, name := range names {
		m, ok := corevms.PrivilegeMask(name)
		if !ok {
			t.Fatalf("no privilege %s", name)
		}

		mask |= m
	}

	return mask
}

// warningHeader matches a SHUTDOWN NODE warning's header, from SYSTEM's
// countdown subprocess, at "NODE Batch".
func warningHeader(node string) *regexp.Regexp {
	return regexp.MustCompile("\n\aSHUTDOWN message on " + node + " from user SYSTEM at " + node + ` Batch   \d\d:\d\d:\d\d` + "\a\n")
}

// TestShutdownNode: SYSMAN's SHUTDOWN NODE run to its end
// (docs/planning/PHASE-184 - web terminal milestone.md, Decision 3), on a
// fast minute. The operator asks for a 7-minute shutdown with a reason
// and a reboot time: SYSMAN says the request was sent; the countdown is
// SYSTEM_1, a subprocess SHOW SYSTEM lists; SHUTDOWN$TIME is defined.
// ALICE, without the privileges, is refused as VMS 7.1 refused H184 with
// only OPER, and sees the warnings at 7, 4, 2, 1, and 0 minutes, "Please
// log off" from 4, the interactive limit 0 by then. At 0 the system
// shuts down: OPCOM's messages, no GOVAX notice, ALICE logged out, and
// the console's last line VMS's.
func TestShutdownNode(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	oper := corevms.UserAccount{Name: "ALICE", UIC: 0o200<<16 | 0o1, Privileges: privilegeMask(t, "OPER", "TMPMBX", "NETMBX")}
	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: []corevms.UserAccount{oper}})
	sys := s.C.RTL.System
	sys.SetShutdownMinute(shutdownMinute)
	node := s.C.RTL.NodeName

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("SET PROCESS/PRIVILEGES=OPER", "MCR SYSMAN SHUTDOWN NODE/MINUTES_TO_SHUTDOWN=7", `WRITE SYS$OUTPUT "REFUSED"`)

	if err := s.RunUntil(func() bool { return strings.Contains(a.Transcript(), "\nREFUSED\n") }); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	op.Type(
		"REPLY/ENABLE=CENTRAL",
		`MCR SYSMAN SHUTDOWN NODE/MINUTES_TO_SHUTDOWN=7/REASON="TEST 184"/REBOOT_TIME="at noon"`,
		"SHOW SYSTEM",
		"SHOW LOGICAL/SYSTEM/FULL SHUTDOWN$TIME",
	)

	if err := s.RunUntil(sys.ShutdownRequested); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	if err := s.ShutDown(op); err != nil {
		t.Fatal(err)
	}

	got := op.Transcript()

	for _, want := range []string{
		"%SYSMAN-I-SHUTDOWN, SHUTDOWN request sent to node " + node + "\n",
		" SYSTEM_1 ",
		`"SHUTDOWN$TIME" [exec] = "`,
		"Message from user SYSTEM on " + node + "\nSYSTEM_1, " + node + " shutdown was requested by the operator.\n",
		corevms.ShutdownComplete + "\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the operator's session has no %q:\n%s", want, got)
		}
	}

	alice := a.Transcript()

	if !strings.Contains(alice, "%SYSMAN-I-NODERR, error returned from node "+node+
		"\n-SYSTEM-F-NOPRIV, insufficient privilege or object protection violation\n") {
		t.Errorf("ALICE wasn't refused:\n%s", alice)
	}

	// Each warning, in order, with its header.
	header := warningHeader(node)
	texts := []string{
		node + " will shut down in 7 minutes; back up at noon.\nTEST 184\a\a\n",
		node + " will shut down in 4 minutes; back up at noon.  Please log off node " + node + ".\nTEST 184\a\a\n",
		node + " will shut down in 2 minutes; back up at noon.  Please log off node " + node + ".\nTEST 184\a\a\n",
		node + " will shut down in 1 minute; back up at noon.  Please log off node " + node + ".\nTEST 184\a\a\n",
		node + " will shut down in 0 minutes; back up at noon.  Please log off node " + node + ".\nTEST 184\a\a\n",
	}

	rest := alice
	for _, text := range texts {
		at := strings.Index(rest, text)
		if at < 0 {
			t.Fatalf("ALICE's session has no warning %q in order:\n%s", text, alice)
		}

		if !header.MatchString(rest[:at]) {
			t.Errorf("no header before %q:\n%s", text, rest[:at])
		}

		rest = rest[at+len(text):]
	}

	if strings.Count(alice, " will shut down in ") != len(texts) {
		t.Errorf("ALICE was warned %d times, want %d:\n%s", strings.Count(alice, " will shut down in "), len(texts), alice)
	}

	if strings.Contains(alice, corevms.ShutdownNotice) || strings.Contains(alice, "logged out at") {
		t.Errorf("ALICE's session has the GOVAX notice or a LOGOUT report:\n%s", alice)
	}

	if !a.Env.Deleted {
		t.Error("ALICE's session is still there")
	}

	if n := sys.InteractiveLimit(); n != 0 {
		t.Errorf("the interactive limit is %d, want 0", n)
	}
}

// TestShutdownNodeCancel: a SHUTDOWN NODE cancelled, as the probe's
// second and third runs cancelled one: by STOP of its subprocess, and by
// the logout of the session that asked. The users are warned at once;
// then nothing more comes, the system stays up past the shutdown's time,
// and SHUTDOWN$TIME and the interactive limit are left as they were.
// Under SHUTDOWN$MINIMUM_MINUTES, SYSMAN says the request was sent, and
// nothing follows (H01).
func TestShutdownNodeCancel(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	manager := corevms.UserAccount{Name: "ALICE", UIC: 0o1<<16 | 0o4, Privileges: privilegeMask(t, "OPER", "SETPRV")}
	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: []corevms.UserAccount{manager, bob}})
	sys := s.C.RTL.System
	sys.SetShutdownMinute(shutdownMinute)
	node := s.C.RTL.NodeName

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	b, err := s.Login("BOB")
	if err != nil {
		t.Fatal(err)
	}

	limit := sys.InteractiveLimit()

	// Under the minimum, nothing is done.
	op.Type(
		"DEFINE/SYSTEM SHUTDOWN$MINIMUM_MINUTES 15",
		"MCR SYSMAN SHUTDOWN NODE/MINUTES_TO_SHUTDOWN=10",
		"SHOW LOGICAL/SYSTEM SHUTDOWN$TIME",
		"DEASSIGN/SYSTEM SHUTDOWN$MINIMUM_MINUTES",
		"MCR SYSMAN SHUTDOWN NODE/MINUTES_TO_SHUTDOWN=12",
		"STOP SYSTEM_1",
		"SHOW LOGICAL/SYSTEM/FULL SHUTDOWN$TIME",
		`WRITE SYS$OUTPUT "STOPPED"`,
	)

	if err := s.RunUntil(func() bool { return strings.Contains(op.Transcript(), "\nSTOPPED\n") }); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	// ALICE asks for one, and logs out.
	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("SET PROCESS/PRIVILEGES=(OPER,SETPRV)", "MCR SYSMAN SHUTDOWN NODE/MINUTES_TO_SHUTDOWN=12", "LOGOUT")

	if err := s.RunUntil(func() bool { return a.Env.Deleted }); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	// Past both shutdowns' times, nothing has happened.
	past := time.Now().Add(14 * shutdownMinute)
	if err := s.RunUntil(func() bool { return sys.ShutdownRequested() || time.Now().After(past) }); err != nil {
		t.Fatal(err)
	}

	if sys.ShutdownRequested() {
		t.Fatalf("the system shut down:\n%s", op.Transcript())
	}

	got := op.Transcript()

	for _, want := range []string{
		"$ MCR SYSMAN SHUTDOWN NODE/MINUTES_TO_SHUTDOWN=10\n%SYSMAN-I-SHUTDOWN, SHUTDOWN request sent to node " + node +
			"\n$ SHOW LOGICAL/SYSTEM SHUTDOWN$TIME\n%SHOW-S-NOTRAN, no translation for logical name SHUTDOWN$TIME\n",
		"$ STOP SYSTEM_1\n$ SHOW LOGICAL/SYSTEM/FULL SHUTDOWN$TIME\n   \"SHUTDOWN$TIME\" [exec] = \"",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the operator's session has no %q:\n%s", want, got)
		}
	}

	// BOB was warned once by each, at 12 minutes, and by no one else.
	bobs := b.Transcript()
	if n := strings.Count(bobs, " will shut down in 12 minutes; back up later.\a\a\n"); n != 2 || strings.Count(bobs, " will shut down in ") != 2 {
		t.Errorf("BOB's warnings, want two at 12 minutes:\n%s\nALICE's session:\n%s", bobs, a.Transcript())
	}

	if n := sys.InteractiveLimit(); n != limit {
		t.Errorf("the interactive limit is %d, want %d as before", n, limit)
	}
}
