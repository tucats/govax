package console_test

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console"
	"github.com/tucats/govax/internal/hostprint"
	"github.com/tucats/govax/internal/testproc"
)

// A print job across govax's sessions (docs/planning/PHASE-161 - print
// queues.md, subtask 16): entered on a stopped SYS$PRINT, it waits there
// when govax stops; the next session's manager finds it pending, and it
// prints when the queue starts, through the host's shell, the command
// one that copies the host file into a directory of the test's
// (Decision 15: no test reaches a printer).

// copyingPrinter makes c's printers print through the host's shell with
// a command that copies each host file into dir, spooled in spool.
func copyingPrinter(c *console.Console, spool, dir string) {
	command := "cp %FILE% '" + dir + "'"
	if runtime.GOOS == "windows" {
		command = "Copy-Item -LiteralPath %FILE% -Destination '" + dir + "'"
	}

	c.RTL.System.PrintHost.Runner = hostprint.ShellRunner{}
	c.RTL.System.PrintHost.Settings = func(key string) string {
		switch key {
		case hostprint.DefaultKey(hostprint.FieldQueue):
			return spool
		case hostprint.DefaultKey(hostprint.FieldCommand):
			return command
		}

		return ""
	}
}

func TestPrintJobAcrossSessions(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	if testing.Short() {
		t.Skip("prints through the host's shell")
	}

	dsk := filepath.Join(t.TempDir(), "prt161.dsk")
	path := filepath.Join(t.TempDir(), "qman.json")
	spool, printed := t.TempDir(), t.TempDir()

	c, dispatch := batchSession(t, dsk, path, true)
	copyingPrinter(c, spool, printed)

	for _, line := range []string{
		"OPEN/WRITE F BAT98$DISK:[BAT98SCR]WAITING.TXT",
		`WRITE F "Printed in the next session"`,
		"CLOSE F",
		"INITIALIZE/QUEUE/ON=LPA0: SYS$PRINT",
	} {
		if got := dispatch(line); got != "" {
			t.Fatalf("%s: %q", line, got)
		}
	}

	out := dispatch("PRINT BAT98$DISK:[BAT98SCR]WAITING.TXT")
	if !strings.Contains(out, "pending status caused by queue stopped state") {
		t.Fatalf("PRINT: %q", out)
	}

	entry := regexp.MustCompile(`entry (\d+)`).FindStringSubmatch(out)[1]

	// govax stops.
	c.EndSession()

	if err := c.Mounts.DismountAll(); err != nil {
		t.Fatal(err)
	}

	// The next session finds the job pending, and prints it when the
	// queue starts.
	c2, dispatch2 := batchSession(t, dsk, path, false)
	t.Cleanup(func() { _ = c2.Mounts.DismountAll() })
	copyingPrinter(c2, spool, printed)

	if got := dispatch2("SHOW ENTRY/FULL " + entry); !strings.Contains(got, "Pending (queue stopped)") ||
		!strings.Contains(got, "WAITING.TXT") {
		t.Fatalf("the job after the restart:\n%s", got)
	}

	for _, line := range []string{"START/QUEUE SYS$PRINT", "SYNCHRONIZE/ENTRY=" + entry} {
		if got := dispatch2(line); got != "" {
			t.Errorf("%s: %q", line, got)
		}
	}

	data, err := os.ReadFile(filepath.Join(printed, "SYS_PRINT-WAITING.TXT"))
	if err != nil || !strings.Contains(string(data), "Printed in the next session") {
		t.Errorf("printed: %q, %v", data, err)
	}

	if entries, _ := os.ReadDir(spool); len(entries) != 0 {
		t.Errorf("the queue directory kept %d files", len(entries))
	}
}
