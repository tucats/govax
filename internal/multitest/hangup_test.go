package multitest_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// hungUpGone checks what a session's hang-up leaves: process 1 alone, the
// unit idle, and no LOGOUT report on the line.
func hungUpGone(t *testing.T, s *multitest.System, l *multitest.Line) {
	t.Helper()

	if n := len(s.C.RTL.Processes()); n != 1 {
		t.Errorf("%d processes after the hang-up, want process 1 alone", n)
	}

	if msg := unitIdle(s, l.Terminal().Device()); msg != "" {
		t.Error(msg)
	}

	if got := l.Transcript(); strings.Contains(got, "logged out") {
		t.Errorf("a hung-up session wrote a logout report:\n%s", got)
	}
}

// TestHangUpAtPrompt is a session's line hanging up at its prompt, with a
// subprocess running: the whole tree is deleted, with no report.
func TestHangUpAtPrompt(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Accounts: []corevms.UserAccount{alice}})

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("SPAWN/NOWAIT/PROCESS=ALICE_SUB WAIT 1:0:0")

	if err := s.Run(); err != nil {
		t.Fatal(err)
	}

	a.HangUp()

	if err := s.Run(); err != nil {
		t.Fatal(err)
	}

	hungUpGone(t, s, a)
}

// TestHangUpInImage is a hang-up while the session runs an image that
// never waits: the image goes with the process.
func TestHangUpInImage(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Homes: true, Accounts: []corevms.UserAccount{alice}})

	s.WriteFile("DUA1:[ALICE]LOOP.MAR",
		"        .TITLE  LOOP",
		"        .ENTRY  START,^M<>",
		"10$:    BRB     10$",
		"        .END    START")

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("MACRO LOOP", "LINK LOOP", "RUN LOOP")
	a.PressHangUp()

	if err := s.Run(); err != nil {
		t.Fatal(err)
	}

	hungUpGone(t, s, a)
}

// TestHangUpSuspended is a hang-up of a session whose process is
// suspended: it is deleted at once (govax's choice: VMS's DCL would wait
// for a resume).
func TestHangUpSuspended(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Accounts: []corevms.UserAccount{alice}})

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("SHOW TIME")

	if err := s.Run(); err != nil {
		t.Fatal(err)
	}

	if out := s.Dispatch(fmt.Sprintf("SET PROCESS/SUSPEND/IDENTIFICATION=%08X", a.Env.Process.PID)); out != "" {
		t.Fatalf("SET PROCESS/SUSPEND: %s", out)
	}

	a.HangUp()

	if err := s.Run(); err != nil {
		t.Fatal(err)
	}

	hungUpGone(t, s, a)
}
