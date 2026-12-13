package multitest_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// TestConsoleDebugOutput: in a multiuser system, SET DEBUG's trace goes
// to the console, OPA0:, through its terminal's driver: each line on a
// row of its own, ended by a carriage return as well as a line feed (the
// host terminal is raw, with no output processing), never written over
// a line the session wrote; and each line starts with the PID of the
// process whose trace it is.
func TestConsoleDebugOutput(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true})

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	op.Type(
		"SET DEBUG DCL",
		`WRITE SYS$OUTPUT "HELLO"`,
		`WRITE SYS$OUTPUT "PID=",F$GETJPI("","PID")`,
		"SET DEBUG NODCL",
		"LOGOUT",
		"Y")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	if err := s.ShutDown(op); err != nil {
		t.Fatal(err)
	}

	raw := op.RawOutput()

	m := regexp.MustCompile(`PID=([0-9A-F]{8})\r`).FindStringSubmatch(raw)
	if m == nil {
		t.Fatalf("the transcript has no PID=:\n%q", raw)
	}

	pid := m[1]

	// Every line feed the trace's lines end with comes after a carriage
	// return, and every trace line starts a row, after the carriage
	// return the command's first record gets.
	for _, want := range []string{
		"\n\r" + pid + " DEBUG(DCL): parsing \"WRITE SYS$OUTPUT \\\"HELLO\\\"\"\r",
		"\n\r" + pid + " DEBUG(DCL): parsing \"SET DEBUG NODCL\"\r",
	} {
		if !strings.Contains(raw, want) {
			t.Errorf("the console's output has no %q:\n%q", want, raw)
		}
	}

	if i := strings.Index(raw, "DEBUG("); i >= 0 && strings.Contains(raw[i:], "\"\n") {
		t.Errorf("a trace line ends with a bare line feed:\n%q", raw)
	}

	if !strings.Contains(raw, "\"SET DEBUG NODCL\"\r\n\r\x00$ LOGOUT") {
		t.Errorf("the prompt after the last trace line isn't on a row of its own:\n%q", raw)
	}

	// HELLO, DCL's write, goes on the row below the trace's line, and
	// so does the next prompt.
	if !strings.Contains(raw, "\"\"\r\nHELLO\r\n\r\x00$ WRITE") {
		t.Errorf("the transcript has no HELLO on a row of its own:\n%q", raw)
	}
}
