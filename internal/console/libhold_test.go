package console_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/console"
	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/cpu"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// A LIBRARY waiting for a library another process has open
// (docs/planning/PHASE-155 - library updates.md, subtask 3): the wait is a
// real one, the holder running meanwhile, and a Ctrl/C ends it.

// libHoldConsole is a console with the scheduler on, a scratch volume DUA1:
// as the default, an empty text library T.TLB, and TWO.TXT; and a
// subprocess HOLDER, spawned with /NOWAIT, holding T.TLB open with no
// sharing (DCL's OPEN/READ/WRITE) for hold, a delta time, before it closes
// it. run dispatches a line and returns its output and error.
func libHoldConsole(t *testing.T, hold string) (c *console.Console, run func(string) (string, error)) {
	t.Helper()

	c, out := scheduledConsole(t, longQuantum, brbSelf)
	d := console.NewDispatcher(c, consoletest.ConsoleGrammar(t))

	run = func(line string) (string, error) {
		out.Reset()

		err := d.Dispatch(line)

		return strings.ReplaceAll(out.String(), "\r", ""), err
	}

	must := func(line string) {
		if text, err := run(line); err != nil {
			t.Fatalf("%s: %v\n%s", line, err, text)
		}
	}

	dir := t.TempDir()
	dsk := filepath.Join(dir, "hold.dsk")
	two := filepath.Join(dir, "two.txt")

	if err := os.WriteFile(two, []byte("two\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	for _, line := range []string{
		`INITIALIZE/CONTAINER "` + dsk + `" /DEVICE=RD53 HOLD`,
		`MOUNT/WRITE DUA1 /CONTAINER="` + dsk + `"`,
		"SET DEFAULT DUA1:[000000]",
		"LIBRARY/CREATE/TEXT T",
		`COPY "` + two + `"/HOST TWO.TXT`,
	} {
		must(line)
	}

	holder := writeProcedure(t, dir, "hold.com",
		"$ OPEN/READ/WRITE LIB DUA1:[000000]T.TLB",
		"$ WAIT "+hold,
		"$ CLOSE LIB",
	)

	must("SPAWN/NOWAIT/PROCESS=HOLDER @" + holder)

	// The subprocess opens the library while process 1 waits.
	must("WAIT 00:00:00.20")

	return c, run
}

// TestLibraryWaitsForOpenLibrary has LIBRARY change a library a subprocess
// has open: it waits for the subprocess to close it, then makes its change.
func TestLibraryWaitsForOpenLibrary(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	_, run := libHoldConsole(t, "00:00:00.60")

	start := time.Now()

	out, err := run("LIBRARY/TEXT T TWO.TXT")
	if err != nil {
		t.Fatalf("LIBRARY: %v\n%s", err, out)
	}

	// It waited for the holder's WAIT: most of its 0.6 seconds, less the
	// 0.2 process 1 waited first.
	if elapsed := time.Since(start); elapsed < 200*time.Millisecond {
		t.Errorf("LIBRARY took %v: it didn't wait for the library", elapsed)
	}

	listing, err := run("LIBRARY/LIST/TEXT T")
	if err != nil || !strings.Contains(listing, "TWO") {
		t.Errorf("LIBRARY/LIST: %v\n%s", err, listing)
	}
}

// TestLibraryWaitCtrlC has a Ctrl/C end LIBRARY's wait for a library a
// subprocess has open: the command ends soon after, with no message and
// $STATUS SS$_CONTROLY, the library unchanged.
func TestLibraryWaitCtrlC(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	c, run := libHoldConsole(t, "00:00:30")

	// The key is pressed once the command has had time to be waiting.
	// It is held for the command, as the front ends hold a key typed
	// after a command has begun (cpu.Engine.HoldAttentionKey): on a host
	// so slow that the command isn't waiting yet, the key ends the wait
	// as it begins. A key that wasn't held would be forgotten there,
	// and the wait would last its 30 seconds.
	go func() {
		time.Sleep(300 * time.Millisecond)
		c.Engine.HoldAttentionKey(cpu.AttentionCtrlC)
	}()

	start := time.Now()
	out, err := run("LIBRARY/TEXT T TWO.TXT")

	if elapsed := time.Since(start); elapsed > 10*time.Second {
		t.Errorf("LIBRARY took %v: the Ctrl/C didn't end its wait", elapsed)
	}

	var cond vmserrors.ConditionError
	if !errors.As(err, &cond) || cond.Status != vmsdef.Symbols["SS$_CONTROLY"] ||
		!vmserrors.MessageInhibited(err) || strings.Contains(out, "LIBRAR-") {
		t.Fatalf("LIBRARY: %v\n%q", err, out)
	}

	_, _ = run("STOP HOLDER")

	if listing, _ := run("LIBRARY/LIST/TEXT T"); strings.Contains(listing, "TWO") {
		t.Errorf("TWO was inserted:\n%s", listing)
	}
}
