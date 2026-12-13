package multitest_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// TestSetBroadcast: SET BROADCAST and SHOW BROADCAST at a user's terminal
// (docs/planning/PHASE-150 - operators and users.md, Decision 5), in the
// probe's words; SET BROADCAST=(NOALL,...) is NOTNEG, as on VMS 7.1; the
// classes are the session's, and the next login has them all enabled
// again.
func TestSetBroadcast(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{alice}})

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("SHOW BROADCAST", "SET BROADCAST=(NOMAIL,NOUSER3)", "SHOW BROADCAST",
		"SET BROADCAST=(NOALL,USER1)", "SET BROADCAST=NONE", "SHOW BROADCAST",
		"SET BROADCAST=ALL", "SET TERMINAL/NOBROADCAST", "SHOW BROADCAST",
		"SET BROADCAST=NOGENERAL", "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	got := a.Transcript()

	for _, want := range []string{
		"$ SHOW BROADCAST\nBroadcasts are enabled for all classes\n",
		"$ SHOW BROADCAST\nBroadcasts are currently disabled for:\n    MAIL\n    USER3\n",
		"%DCL-W-NOTNEG, qualifier or keyword not negatable - remove \"NO\" or omit\n \\NOALL\\\n",
		"$ SHOW BROADCAST\nBroadcasts are disabled for all classes\n",
		"$ SHOW BROADCAST\nBroadcasts are enabled for all classes\n" +
			"Terminal is set \"No Broadcast\"; no broadcast messages will be displayed.\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("want %q in:\n%s", want, got)
		}
	}

	// A new login starts with every class enabled.
	again, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	again.Type("SHOW BROADCAST", "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, again.Transcript())
	}

	if want := "$ SHOW BROADCAST\nBroadcasts are enabled for all classes\n"; !strings.Contains(again.Transcript(), want) {
		t.Errorf("the next login:\n%s", again.Transcript())
	}
}

// TestBroadcastMidLine: a broadcast to every user's terminal (Decision 1)
// reaches each at once: at one where a line is half typed, the message is
// written on a row of its own and the prompt and the line again after it,
// and the line, finished, is read whole; a terminal whose class is
// disabled refuses it.
func TestBroadcastMidLine(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{alice, bob}})

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	b, err := s.Login("BOB")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("SET BROADCAST=NOURGENT")
	b.Type(`WRITE SYS$OUTPUT "ready"`)

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s\n%s", err, a.Transcript(), b.Transcript())
	}

	b.Feed(`WRITE SYS$OUTPUT "half`)

	if err := s.RunUntil(func() bool { return strings.HasSuffix(b.RawOutput(), `"half`) }); err != nil {
		t.Fatalf("%v\n%q", err, b.RawOutput())
	}

	sys := s.C.RTL.System
	terminals := []*corevms.Terminal{a.Terminal(), b.Terminal()}

	if sent, refused := sys.Broadcast(terminals, "news for all", corevms.BroadcastGeneral); sent != 2 || refused != 0 {
		t.Errorf("GENERAL: sent %d, refused %d", sent, refused)
	}

	if sent, refused := sys.Broadcast(terminals, "urgent news", corevms.BroadcastUrgent); sent != 1 || refused != 1 {
		t.Errorf("URGENT: sent %d, refused %d; want ALICE's terminal to refuse it", sent, refused)
	}

	b.Feed(" done\"\r")
	b.Type("LOGOUT")
	a.Type("LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s\n%s", err, a.Transcript(), b.Transcript())
	}

	raw := b.RawOutput()
	if want := "\"half\r\n\r\nnews for all\r\n\r\x00$ WRITE SYS$OUTPUT \"half"; !strings.Contains(raw, want) {
		t.Errorf("BOB's terminal: want %q in %q", want, raw)
	}

	if !strings.Contains(b.Transcript(), "\nhalf done\n") {
		t.Errorf("BOB's line wasn't read whole:\n%s", b.Transcript())
	}

	if got := a.Transcript(); !strings.Contains(got, "news for all") || strings.Contains(got, "urgent news") {
		t.Errorf("ALICE's terminal:\n%s", got)
	}
}
