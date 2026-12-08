package console_test

import (
	"os"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console"
	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/testproc"
)

// TestRecall_subprocess: a spawned subprocess's DCL keeps a recall buffer
// of its own, of the commands typed at its terminal. A command RECALL
// puts back is written after the next prompt, and what is typed is added
// to its end, so that an empty line runs it (docs/planning/PHASE-143 -
// terminal line editing.md, Decision 7).
func TestRecall_subprocess(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	// The commands that install TYPE.EXE would be in process 1's buffer.
	if os.Getenv(console.TypeImageEnv) != "" {
		t.Skip("process 1's recall buffer holds TYPE.EXE's installation")
	}

	c, out := scheduledConsole(t, longQuantum, brbSelf)
	d := console.NewDispatcher(c, consoletest.ConsoleGrammar(t))

	if err := d.Dispatch("X = 1"); err != nil {
		t.Fatal(err)
	}

	c.In = strings.NewReader(strings.Join([]string{
		`WRITE SYS$OUTPUT "one"`,
		"Y = 2",
		"RECALL/ALL",
		"RECALL W",
		"",
		"RECALL/ALL",
		"LOGOUT",
	}, "\n") + "\n")

	out.Reset()

	if err := d.Dispatch("SPAWN"); err != nil {
		t.Fatalf("SPAWN: %v\n%s", err, out)
	}

	got := strings.Join(programLines(out.String()), "|")

	// The subprocess's buffer starts empty: process 1's X = 1 isn't in
	// it. RECALL W writes the command after the next prompt, and the
	// empty line typed there runs it.
	want := `$ one|$ $   1 Y = 2|  2 WRITE SYS$OUTPUT "one"|$ $ WRITE SYS$OUTPUT "one"one|` +
		`$   1 WRITE SYS$OUTPUT "one"|  2 Y = 2|  3 WRITE SYS$OUTPUT "one"|$ `

	if !strings.Contains(got, want) {
		t.Errorf("the subprocess wrote:\n%q\nwant it to contain\n%q", got, want)
	}

	// Process 1's buffer has only its own commands.
	if lines := c.RecallLines(); strings.Join(lines, "|") != "SPAWN|X = 1" {
		t.Errorf("process 1's recall buffer: %q", lines)
	}
}
