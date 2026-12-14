package termscript

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// The tests of REQUIRES and CLEANUP (ends.go). The expected texts and
// keys were worked out by hand from ends.go's comment before the first
// run.

// TestRequires: what REQUIRES checks against the connection, or the run
// with none, and what loading refuses.
func TestRequires(t *testing.T) {
	t.Parallel()

	simh, _ := LibraryConnection("simh")
	ssh, _ := LibraryConnection("ssh-govax")
	test := &ConnectionFile{Name: "test.connection", Src: testConnection}
	exchanging := &ConnectionFile{Name: "x.connection",
		Src: "CONNECTION x\n    TRANSPORT COMMAND \"x\"\n    EXCHANGE CONTAINER \"DUA1:\"\nEND CONNECTION\n"}

	tests := []struct {
		name    string
		conn    *ConnectionFile
		console string
		target  string
		script  string
		unmet   string // the RequirementError's reason, or ""
		syntax  string // the SyntaxError's reason, or ""
	}{
		{name: "logins met", conn: test, script: "REQUIRES LOGINS 2\n"},
		{name: "logins unmet", conn: test, script: "\nREQUIRES LOGINS 3\n",
			unmet: "the script requires 3 logins at once, and the connection test allows 2"},
		{name: "logins at the console", console: "SYSTEM", target: TargetGovax, script: "REQUIRES LOGINS 2\n",
			unmet: "the script requires 2 logins at once, and govax's console allows 1"},
		{name: "logins with no connection", target: TargetVMS, script: "REQUIRES logins 2\n",
			unmet: "the script requires 2 logins at once, and the run allows 1"},
		{name: "target met", conn: simh, script: "REQUIRES TARGET VMS\n"},
		{name: "target unmet", conn: ssh, script: "REQUIRES TARGET vms\n",
			unmet: "the script requires the target VMS, and the connection ssh-govax's is GOVAX"},
		{name: "target unknown", script: "REQUIRES TARGET GOVAX\n"},
		{name: "in an IF", conn: simh, script: "IF TARGET VMS\n    REQUIRES TARGET GOVAX\nEND IF\n",
			unmet: "the script requires the target GOVAX, and the connection simh's is VMS"},
		{name: "a count", script: "REQUIRES LOGINS 0\n",
			syntax: "REQUIRES LOGINS is followed by how many logins at once the script needs, from 1 to 99"},
		{name: "a target", script: "REQUIRES TARGET VAX\n", syntax: "REQUIRES TARGET is followed by VMS or GOVAX"},
		{name: "exchange", script: "REQUIRES EXCHANGE FILES\n",
			syntax: "REQUIRES EXCHANGE is followed by CONTAINER or TYPED"},
		{name: "exchange met", conn: exchanging, script: "REQUIRES EXCHANGE container\n"},
		{name: "exchange unmet", conn: exchanging, script: "REQUIRES EXCHANGE TYPED\n",
			unmet: "the script requires a typed exchange, and the connection x's is container"},
		{name: "exchange none", conn: test, script: "REQUIRES EXCHANGE CONTAINER\n",
			unmet: "the script requires a container exchange, and the connection test has none"},
		{name: "exchange at the console", console: "SYSTEM", target: TargetGovax, script: "REQUIRES EXCHANGE CONTAINER\n",
			unmet: "the script requires a container exchange, and govax's console has none"},
		{name: "another word", script: "REQUIRES DISKS 2\n",
			syntax: requiresForm + ", not REQUIRES DISKS"},
		{name: "alone", script: "REQUIRES\n", syntax: requiresForm},
		{name: "in a procedure", script: "PROCEDURE P\n    REQUIRES LOGINS 1\nEND PROCEDURE\nP\n",
			syntax: "REQUIRES stands in the main script, not in a procedure or a connection (in procedure P, called from line 4 of probe.script)"},
		{name: "in CONNECT", conn: &ConnectionFile{Name: "c.connection",
			Src: "CONNECTION c\n    TRANSPORT COMMAND \"x\"\n    CONNECT\n        REQUIRES LOGINS 1\n    END CONNECT\nEND CONNECTION\n"},
			syntax: "a CONNECT block can't hold REQUIRES"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, err := ParseWith("probe.script", tc.script, LoadOptions{Connection: tc.conn, Console: tc.console,
				Target: tc.target, Include: noHostFiles})

			var (
				re *RequirementError
				se *SyntaxError
			)

			switch {
			case tc.unmet != "":
				if !errors.As(err, &re) || re.Reason != tc.unmet || re.Script != "probe.script" {
					t.Errorf("got %v (%+v), want the requirement %q", err, re, tc.unmet)
				}
			case tc.syntax != "":
				if !errors.As(err, &se) || se.Reason != tc.syntax {
					t.Errorf("got %v (%+v), want the syntax error %q", err, se, tc.syntax)
				}
			case err != nil:
				t.Errorf("got %v", err)
			}
		})
	}

	_, err := ParseWith("probe.script", "\nREQUIRES LOGINS 3\n", LoadOptions{Connection: test, Include: noHostFiles})

	var re *RequirementError
	if !errors.As(err, &re) || re.Line != 2 || err.Error() != "script probe.script's requirement at line 2 can't be met" {
		t.Errorf("the error: %v", err)
	}
}

// TestCleanupLoad: CLEANUP stays in the list, bracketed, where it is
// written; what loading refuses.
func TestCleanupLoad(t *testing.T) {
	t.Parallel()

	sc, err := Parse("t.script", "TYPE \"A\"\nCLEANUP\n    TYPE \"OFF\"\nEND CLEANUP\nTYPE \"B\"\n")
	if err != nil {
		t.Fatal(err)
	}

	if got := texts(sc.Statements); strings.Join(got, "|") != `1 TYPE "A"|2 CLEANUP|3 TYPE "OFF"|4 END CLEANUP|5 TYPE "B"` {
		t.Errorf("expanded: %q", got)
	}

	if sc.cleanup == nil || sc.cleanup.begin != 1 || sc.cleanup.end != 3 {
		t.Errorf("the span: %+v", sc.cleanup)
	}

	for src, want := range map[string]string{
		"CLEANUP\nEND CLEANUP\nCLEANUP\nEND CLEANUP\n":            "a script has one CLEANUP block, and this one's is at line 1",
		"CLEANUP NOW\nEND CLEANUP\n":                              "CLEANUP stands alone on its line",
		"CASE A01\n    CLEANUP\n    END CLEANUP\nEND CASE\n":      "CLEANUP can't be inside a block (the CASE begun at line 1)",
		"CLEANUP\n    CASE A01\n    END CASE\nEND CLEANUP\n":      "a CASE can't be inside CLEANUP",
		"PROCEDURE P\n    CLEANUP\n    END CLEANUP\nEND PROCEDURE\n": "CLEANUP can't be inside a block (the PROCEDURE begun at line 1)",
	} {
		_, err := Parse("t.script", src)

		var se *SyntaxError
		if !errors.As(err, &se) || se.Reason != want {
			t.Errorf("%q: %v, want %q", src, err, want)
		}
	}

	_, err = loadWith("c.connection", "CONNECTION c\n    TRANSPORT COMMAND \"x\"\n    DISCONNECT\n        CLEANUP\n        END CLEANUP\n    END DISCONNECT\nEND CONNECTION\n", "")

	var se *SyntaxError
	if !errors.As(err, &se) || se.Reason != "a DISCONNECT block can't hold CLEANUP" {
		t.Errorf("CLEANUP in DISCONNECT: %v", err)
	}
}

// cleanupConnection is a connection whose DISCONNECT types OFF and waits
// for the end, for the tests of every end.
const cleanupConnection = "CONNECTION c\n    TRANSPORT COMMAND \"x\"\n    DISCONNECT\n        TYPE \"OFF\"\n        WAIT END TIMEOUT 5\n    END DISCONNECT\nEND CONNECTION\n"

// TestCleanupEnds: CLEANUP runs once at every end, then DISCONNECT: the
// last statement, a failure that stops the script, WATCH ... STOP, EXIT,
// and the operator's stop; a failure in it ends it, and DISCONNECT still
// runs.
func TestCleanupEnds(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name, script string
		cues         []cue
		typed        string
		failures     int
		notes        []string
	}{
		{name: "the end", script: "CLEANUP\n    TYPE \"CLEAN\"\nEND CLEANUP\nTYPE \"WORK\"\n",
			typed: "WORK\rCLEAN\rOFF\r", notes: []string{"# 4 TYPE \"WORK\"\n# 1 CLEANUP\n# 2 TYPE \"CLEAN\"\n# 3 END CLEANUP\n# c.connection:4 TYPE \"OFF\"\n"}},
		{name: "a failure", script: "TYPE \"WORK\"\nWAIT \"never\" TIMEOUT 0\nTYPE \"NOT\"\nCLEANUP\n    TYPE \"CLEAN\"\nEND CLEANUP\n",
			typed: "WORK\rCLEAN\rOFF\r", failures: 1},
		{name: "a watch's stop", script: "WATCH \"PANIC\" STOP\nCLEANUP\n    TYPE \"CLEAN\"\n    WAIT \"ok\"\nEND CLEANUP\nTYPE \"WORK\"\nTYPE \"NOT\"\n",
			cues:  []cue{{on: "WORK\r", send: "PANIC"}, {on: "CLEAN\r", send: "ok PANIC"}},
			typed: "WORK\rCLEAN\rOFF\r", failures: 1},
		{name: "EXIT", script: "CLEANUP\n    TYPE \"CLEAN\"\nEND CLEANUP\nEXIT\nTYPE \"NOT\"\n",
			typed: "CLEAN\rOFF\r"},
		{name: "a failure in CLEANUP", script: "CLEANUP\n    WAIT \"never\" TIMEOUT 0\n    TYPE \"NOT\"\nEND CLEANUP\nSET FAILURE CONTINUE\n",
			typed: "OFF\r", failures: 1, notes: []string{"# the CLEANUP failed\n# c.connection:4 TYPE \"OFF\"\n"}},
		{name: "no CLEANUP", script: "TYPE \"WORK\"\n", typed: "WORK\rOFF\r"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			sc, err := loadWith("c.connection", cleanupConnection, tc.script)
			if err != nil {
				t.Fatal(err)
			}

			f := newFake("", false, append(tc.cues, cue{on: "OFF\r", end: true})...)

			res := sc.Run(NewSession(blindTerm{f}, Options{Name: "t.script"}))
			if f.typed() != tc.typed || len(res.Failures) != tc.failures {
				t.Errorf("typed %q, want %q; failures %+v\n%s", f.typed(), tc.typed, res.Failures, res.Capture)
			}

			for _, note := range tc.notes {
				if !strings.Contains(res.Capture, note) {
					t.Errorf("the capture lacks %q:\n%s", note, res.Capture)
				}
			}
		})
	}
}

// TestCleanupStops: the operator's first stop ends the script's
// statements, and CLEANUP and DISCONNECT run; with Abort done too, they
// don't. A failed CONNECT runs no CLEANUP, and an ended session neither.
func TestCleanupStops(t *testing.T) {
	t.Parallel()

	script := "CLEANUP\n    TYPE \"CLEAN\"\n    WAIT \"clean\" TIMEOUT 5\nEND CLEANUP\nTYPE \"WORK\"\nWAIT \"never\" TIMEOUT 30\nTYPE \"NOT\"\n"

	sc, err := loadWith("c.connection", cleanupConnection, script)
	if err != nil {
		t.Fatal(err)
	}

	// The first stop, during the WAIT.
	ctx, cancel := context.WithCancel(context.Background())
	f := newFake("", false, cue{on: "WORK\r"}, cue{on: "CLEAN\r", send: "clean"}, cue{on: "OFF\r", end: true})

	time.AfterFunc(100*time.Millisecond, cancel)

	res := sc.Run(NewSession(blindTerm{f}, Options{Name: "t.script", Context: ctx}))
	if f.typed() != "WORK\rCLEAN\rOFF\r" || !res.Stopped || len(res.Failures) != 1 ||
		res.Failures[0].Reason != "stopped by the operator" {
		t.Errorf("a stop: typed %q, %+v\n%s", f.typed(), res.Failures, res.Capture)
	}

	// Both stops: nothing after the statements.
	ctx, cancel = context.WithCancel(context.Background())
	abort, cancelAbort := context.WithCancel(context.Background())

	cancelAbort()

	f = newFake("", false, cue{on: "WORK\r"})

	time.AfterFunc(100*time.Millisecond, cancel)

	res = sc.Run(NewSession(blindTerm{f}, Options{Name: "t.script", Context: ctx, Abort: abort}))
	if f.typed() != "WORK\r" || !res.Stopped {
		t.Errorf("an abort: typed %q, %+v", f.typed(), res.Failures)
	}

	// A CONNECT that fails: DISCONNECT, no CLEANUP.
	conn := "CONNECTION c\n    TRANSPORT COMMAND \"x\"\n    CONNECT\n        WAIT \"sim> \" TIMEOUT 0\n    END CONNECT\n" +
		"    DISCONNECT\n        TYPE \"OFF\"\n    END DISCONNECT\nEND CONNECTION\n"

	sc, err = loadWith("c.connection", conn, "CLEANUP\n    TYPE \"CLEAN\"\nEND CLEANUP\n")
	if err != nil {
		t.Fatal(err)
	}

	f = newFake("", false)
	if sc.Run(NewSession(blindTerm{f}, Options{})); f.typed() != "OFF\r" {
		t.Errorf("a failed CONNECT: typed %q", f.typed())
	}

	// A session that has ended: neither.
	sc, err = loadWith("c.connection", cleanupConnection, "CLEANUP\n    TYPE \"CLEAN\"\nEND CLEANUP\nHANGUP\n")
	if err != nil {
		t.Fatal(err)
	}

	f = newFake("", false)
	if res := sc.Run(NewSession(blindTerm{f}, Options{})); f.typed() != "" || !res.OK() {
		t.Errorf("after a hang-up: typed %q, %+v", f.typed(), res.Failures)
	}
}
