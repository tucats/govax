package multitest_test

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// statusLine matches Ctrl/T's line (docs/planning/PHASE-150 - operators
// and users.md, Decision 11), its process and image column captured.
var statusLine = regexp.MustCompile(`(?m)^GOVAX::(\S+) \d\d:\d\d:\d\d (.{9}) CPU=\d\d:\d\d:\d\d\.\d\d PF=\d+ IO=\d+ MEM=\d+$`)

// TestControlT: Ctrl/T after SET CONTROL=T, as the opr150 probe's C01 to
// C06 typed it. In the middle of a typed line the status line is on a row
// of its own, the line written again after it; during WAIT it names DCL;
// in a subprocess it names the subprocess, before its own SET CONTROL=T;
// SET BROADCAST=NODCL and SET TERMINAL/NOBROADCAST silence it; before SET
// CONTROL=T, and at another user's terminal, Ctrl/T shows nothing. The
// multiuser console has it too.
func TestControlT(t *testing.T) {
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

	b.Type("WRITE SYS$OUTPUT \"before\x14\"")
	a.Type("SET CONTROL=T", "WRITE SYS$OUTPUT \"ctrl\x14")
	a.TypeWhen(func() bool { return strings.Contains(a.Transcript(), "MEM=") }, " t\"")
	a.Type("WAIT 00:00:01")
	a.Press("\x14")
	a.Type(`SPAWN/PROMPT="SUB> "`, "\x14", "LOGOUT",
		"SET BROADCAST=NODCL", "WRITE SYS$OUTPUT \"dcl\x14 off\"", "SET BROADCAST=ALL",
		"SET TERMINAL/NOBROADCAST", "WRITE SYS$OUTPUT \"brd\x14 off\"", "SET TERMINAL/BROADCAST")
	op.Type("SET CONTROL=T", "WRITE SYS$OUTPUT \"op\x14\"")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	as := a.Transcript()

	got := statusLine.FindAllStringSubmatch(as, -1)
	if len(got) != 3 || got[0][1] != "ALICE" || got[0][2] != "  (DCL)  " ||
		got[1][1] != "ALICE" || got[2][1] != "ALICE_1" {
		t.Errorf("ALICE's status lines %q in\n%s", got, as)
	}

	// The typed line is written again after the status line, and goes on.
	if !regexp.MustCompile(`\$ WRITE SYS\$OUTPUT "ctrl\nGOVAX::ALICE [^\n]*\n\$ WRITE SYS\$OUTPUT "ctrl t"\nctrl t\n`).MatchString(as) {
		t.Errorf("the line typed around Ctrl/T:\n%s", as)
	}

	for _, want := range []string{"dcl off\n", "brd off\n"} {
		if !strings.Contains(as, want) {
			t.Errorf("want %q in\n%s", want, as)
		}
	}

	if bs := b.Transcript(); statusLine.MatchString(bs) {
		t.Errorf("BOB's Ctrl/T, without SET CONTROL=T:\n%s", bs)
	}

	if ops := op.Transcript(); !regexp.MustCompile(`(?m)^GOVAX::SYSTEM `).MatchString(ops) {
		t.Errorf("the console's Ctrl/T:\n%s", ops)
	}
}

// TestControlT_countsIO: the status line is a write to the terminal, one
// buffered I/O for the process, so two Ctrl/Ts typed in the middle of a
// line, nothing else between them, show IO= one apart (VMS 7.3 counted
// one for each).
func TestControlT_countsIO(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{alice}})

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	shown := func(n int) func() bool {
		return func() bool { return strings.Count(a.Transcript(), "MEM=") >= n }
	}

	a.Type("SET CONTROL=T", "WRITE SYS$OUTPUT \"io\x14")
	a.KeysWhen(shown(1), func() string { return "\x14" })
	a.TypeWhen(shown(2), "\"")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	as := a.Transcript()

	got := regexp.MustCompile(`(?m)^GOVAX::ALICE .* IO=(\d+) MEM=`).FindAllStringSubmatch(as, -1)
	if len(got) != 2 {
		t.Fatalf("want two status lines in\n%s", as)
	}

	first, _ := strconv.Atoi(got[0][1])
	second, _ := strconv.Atoi(got[1][1])

	if second != first+1 {
		t.Errorf("IO=%d then IO=%d, want one more:\n%s", first, second, as)
	}
}
