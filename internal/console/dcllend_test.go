package console_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/console"
	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/testproc"
)

// Phase 50, subtask 21: the other processes run between DCL commands
// (dcllend.go).

// lendConsole is a console with the scheduler on and its dispatcher, the
// buffer its output goes to, and a function that dispatches a line and
// returns the program's lines (the buffer emptied first).
func lendConsole(t *testing.T) (*console.Console, *bytes.Buffer, func(string) []string) {
	t.Helper()

	c, out := scheduledConsole(t, longQuantum, brbSelf)
	d := console.NewDispatcher(c, consoletest.ConsoleGrammar(t))

	return c, out, func(line string) []string {
		t.Helper()

		out.Reset()

		if err := d.Dispatch(line); err != nil {
			t.Fatalf("%s: %v\n%s", line, err, out.String())
		}

		return programLines(out.String())
	}
}

// lendTries is the most times lendUntil lends the CPU: at the prompt's
// limit of 50 ms a lending, five seconds of the host's time for a
// subprocess that never waits.
const lendTries = 100

// lendUntil lends the other processes the CPU, as process 1 does after
// each command typed at the terminal (Console.LendWhileIdle), until done
// reports true, and reports whether it did.
//
// One command's lending isn't enough for a test to count on: it ends
// when the others are idle, or after promptLendLimit (50 ms) of the
// host's time, whatever they have done by then. That is plenty when the
// host gives the test the CPU, but a test process descheduled by a busy
// host, or stopped by Go's garbage collector, for that long gets its
// prompt back before a subprocess reaches the point the test checks, and
// the test fails now and then under the whole suite's load. So a test
// that needs a subprocess somewhere lends until it is there, as a user
// would press Return at the prompt until it was. done is tested first,
// so when one command's lending did the work this costs nothing.
func lendUntil(c *console.Console, done func() bool) bool {
	for range lendTries {
		if done() {
			return true
		}

		c.LendWhileIdle()
	}

	return done()
}

// onlyProcessOne is a lendUntil test: every other process has gone.
func onlyProcessOne(c *console.Console) func() bool {
	return func() bool { return len(c.RTL.Processes()) == 1 }
}

// writeProcedure writes lines as dir's file name, and returns its path
// quoted, for @.
func writeProcedure(t *testing.T, dir, name string, lines ...string) string {
	t.Helper()

	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	return `"` + path + `"`
}

// indexOf is the index of the first line that is text, or -1.
func indexOf(lines []string, text string) int {
	for i, line := range lines {
		if line == text {
			return i
		}
	}

	return -1
}

// TestLend_spawnNoWait: SPAWN/NOWAIT of one of DCL's commands at the
// terminal runs it while the prompt lends the CPU, and the subprocess
// logs out. (Normally one command's lending does it all; lendUntil
// gives a loaded host's test the lendings it needs.)
func TestLend_spawnNoWait(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}
	c, out, dispatch := lendConsole(t)

	dispatch(`SPAWN/NOWAIT/PROCESS=BACK WRITE SYS$OUTPUT "in the background"`)

	if !lendUntil(c, onlyProcessOne(c)) {
		t.Errorf("%d processes after SPAWN/NOWAIT, want only process 1", len(c.RTL.Processes()))
	}

	got := strings.Join(programLines(out.String()), "|")
	if got != "%DCL-S-SPAWNED, process BACK spawned|in the background" {
		t.Errorf("SPAWN/NOWAIT: %q", got)
	}
}

// TestLend_interleave: a procedure that spawns another with /NOWAIT
// goes on with its commands, and the subprocess's procedure runs its
// commands between them, each process giving the CPU up after a
// command; both run to their ends.
func TestLend_interleave(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}
	c, _, dispatch := lendConsole(t)
	dir := t.TempDir()

	foo := writeProcedure(t, dir, "foo.com",
		`$ WRITE SYS$OUTPUT "foo 1"`,
		`$ WRITE SYS$OUTPUT "foo 2"`,
		`$ WRITE SYS$OUTPUT "foo 3"`,
		`$ WRITE SYS$OUTPUT "foo 4"`,
	)

	lines := []string{"$ SPAWN/NOWAIT/PROCESS=FOO @" + foo}
	for i := 1; i <= 8; i++ {
		lines = append(lines, `$ WRITE SYS$OUTPUT "bar `+string(rune('0'+i))+`"`)
	}

	bar := writeProcedure(t, dir, "bar.com", lines...)

	got := dispatch("@" + bar)

	// FOO's commands come between BAR's, not all after them: FOO, made
	// with a boost above process 1's, has two turns first, then the two
	// take turns, a command each, until FOO is done.
	want := []string{
		"%DCL-S-SPAWNED, process FOO spawned",
		"foo 1", "foo 2", "bar 1", "foo 3", "bar 2", "foo 4",
		"bar 3", "bar 4", "bar 5", "bar 6", "bar 7", "bar 8",
	}

	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got\n%q\nwant\n%q", got, want)
	}

	if n := len(c.RTL.Processes()); n != 1 {
		t.Errorf("%d processes at the end, want only process 1", n)
	}
}

// TestLend_wait: process 1's WAIT lets a subprocess run its whole
// procedure meanwhile; a subprocess's WAIT doesn't stop process 1, whose
// commands run while it waits.
func TestLend_wait(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}
	c, _, dispatch := lendConsole(t)
	dir := t.TempDir()

	foo := writeProcedure(t, dir, "foo.com",
		`$ WRITE SYS$OUTPUT "foo 1"`,
		`$ WRITE SYS$OUTPUT "foo 2"`,
		`$ WRITE SYS$OUTPUT "foo 3"`,
	)

	bar := writeProcedure(t, dir, "bar.com",
		"$ SPAWN/NOWAIT/PROCESS=FOO @"+foo,
		"$ WAIT 00:00:00.20",
		`$ WRITE SYS$OUTPUT "bar after the wait"`,
	)

	got := dispatch("@" + bar)
	if i := indexOf(got, "bar after the wait"); i < 0 || indexOf(got, "foo 3") < 0 || indexOf(got, "foo 3") > i {
		t.Errorf("process 1's WAIT: %q", got)
	}

	slow := writeProcedure(t, dir, "slow.com",
		`$ WRITE SYS$OUTPUT "slow 1"`,
		"$ WAIT 00:00:00.30",
		`$ WRITE SYS$OUTPUT "slow 2"`,
	)

	quick := writeProcedure(t, dir, "quick.com",
		"$ SPAWN/NOWAIT/PROCESS=SLOW @"+slow,
		`$ WRITE SYS$OUTPUT "quick 1"`,
		`$ WRITE SYS$OUTPUT "quick 2"`,
		`$ WRITE SYS$OUTPUT "quick 3"`,
	)

	got = dispatch("@" + quick)
	if indexOf(got, "quick 3") < 0 || indexOf(got, "slow 2") >= 0 {
		t.Errorf("a subprocess's WAIT: %q", got)
	}

	if n := len(c.RTL.Processes()); n != 2 {
		t.Errorf("%d processes while SLOW waits, want 2", n)
	}

	got = dispatch("WAIT 00:00:00.50")
	if indexOf(got, "slow 2") < 0 {
		t.Errorf("after SLOW's WAIT: %q", got)
	}

	if n := len(c.RTL.Processes()); n != 1 {
		t.Errorf("%d processes at the end, want only process 1", n)
	}
}

// TestLend_waitBesideWaitingSubprocess: process 1's WAIT while a
// subprocess's WAIT waits too. Both wait for the host's time, which the
// scheduler waits for in the host; before it did, every process was made
// to retry its wait at once, each retry's instructions counted as
// emulated time in quantum-clock mode, and a WAIT of a second moved the
// clock on by minutes (round 3b's rehearsal, docs/planning/PHASE-90). With no
// timer pending the clock now stands still meanwhile, as it does while
// process 1 waits alone.
func TestLend_waitBesideWaitingSubprocess(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}
	_, _, dispatch := lendConsole(t)

	proc := writeProcedure(t, t.TempDir(), "waits.com",
		`$ WRITE SYS$OUTPUT F$TIME()`,
		`$ SPAWN/NOWAIT/OUTPUT=NL: WAIT 00:00:02`,
		`$ WAIT 00:00:01`,
		`$ WRITE SYS$OUTPUT F$TIME()`,
		`$ WAIT 00:00:02`,
		`$ WRITE SYS$OUTPUT F$TIME()`,
	)

	var times []time.Time

	for _, line := range dispatch("@" + proc) {
		if at, err := time.Parse("_2-Jan-2006 15:04:05.00", strings.TrimSpace(line)); err == nil {
			times = append(times, at)
		}
	}

	if len(times) != 3 {
		t.Fatalf("%d times, want 3", len(times))
	}

	for i := 1; i < len(times); i++ {
		if d := times[i].Sub(times[0]); d < 0 || d > 5*time.Second {
			t.Errorf("time %d is %v after the first; the clock ran away during WAIT", i+1, d)
		}
	}
}
