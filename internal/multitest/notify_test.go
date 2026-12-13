package multitest_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// TestSubmitNotifyMultiuser: a job submitted /NOTIFY in a multiuser
// system tells its user, at each terminal the user is logged in at, that
// it has ended ($SNDJBC's SJC$_NOTIFY), and no one else: not another
// user, nor the console. The notice is a broadcast of class QUEUE, in
// VMS 7.1's bytes (the opr150 probe's N01: a blank line, two bells), so
// a terminal with SET BROADCAST=NOQUEUE isn't told (N04).
func TestSubmitNotifyMultiuser(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Limit: 4, Accounts: []corevms.UserAccount{alice, bob}})

	queues := filepath.Join(t.TempDir(), "qman.json")
	s.C.QueueFile = queues
	s.C.RTL.System.SetQueueFile(queues)

	s.WriteFile("DUA1:[ALICE]QUICK.COM", `$ WRITE SYS$OUTPUT "job done"`)

	for _, cmd := range []string{"START/QUEUE/MANAGER", "INITIALIZE/QUEUE/BATCH/START NOTIFY147_Q"} {
		if out := s.Dispatch(cmd); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Fatalf("%s: %s", cmd, out)
		}
	}

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	var lines []*multitest.Line

	for _, user := range []string{"ALICE", "ALICE", "BOB", "ALICE"} {
		l, err := s.Login(user)
		if err != nil {
			t.Fatalf("login %s: %v", user, err)
		}

		lines = append(lines, l)
	}

	lines[3].Type("SET BROADCAST=NOQUEUE")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, lines[3].Transcript())
	}

	lines[0].Type("SUBMIT/NOTIFY/NOPRINTER/QUEUE=NOTIFY147_Q DUA1:[ALICE]QUICK.COM")

	const notice = "(queue NOTIFY147_Q, entry 1) completed"

	if err := s.RunUntil(func() bool {
		return strings.Contains(lines[0].Transcript(), notice) && strings.Contains(lines[1].Transcript(), notice)
	}); err != nil {
		t.Fatalf("%v\n%s\n%s", err, lines[0].Transcript(), lines[1].Transcript())
	}

	if strings.Contains(lines[2].Transcript(), notice) || strings.Contains(op.Transcript(), notice) {
		t.Errorf("another user, or the console, was told:\n%s\n%s", lines[2].Transcript(), op.Transcript())
	}

	if strings.Contains(lines[3].Transcript(), notice) {
		t.Errorf("a terminal with SET BROADCAST=NOQUEUE was told:\n%s", lines[3].Transcript())
	}

	if raw := lines[1].RawOutput(); !strings.Contains(raw, "$ \r\n\r\n\a\aJob QUICK "+notice+"\r\n\r\x00$ ") {
		t.Errorf("the notice at an empty prompt: %q", raw)
	}
}
