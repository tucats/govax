package console_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console"
	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/vmserrors"
)

// TestSel139Probe rehearses Phase 139's probe (testdata/sel139) on govax,
// so that a VAX round isn't lost to a mistake in its own DCL: SEL139.COM's
// whole run and SEL139T.COM's /CONFIRM cases (which, with no terminal to
// ask, take nothing). govax lacks some of what the probe uses
// (DIRECTORY/DATE's keywords, and SEARCH, APPEND, SET DIRECTORY until
// subtasks 10-12), so those lines are messages here; what is checked is that each procedure
// reaches its end with every case run, and that its own lines (symbols,
// labels, subroutines, substitution) are right. SEL139_DUMP names a file
// to write the log to, for reading.
func TestSel139Probe(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	if testing.Short() {
		t.Skip("the probe's whole run is long")
	}

	// The host's clock: F$TIME's marks must be the clock RMS dates the
	// files by, the host's. The deterministic clock (which WAIT moves on)
	// keeps close to it here, but drifts by the host time commands take.
	setSetting(t, "vax.hardware.clock", "true")

	c, buf := scheduledConsole(t, longQuantum, brbSelf)
	d := console.NewDispatcher(c, consoletest.ConsoleGrammar(t))
	dispatch := func(line string) string {
		t.Helper()
		buf.Reset()

		if err := d.Dispatch(line); err != nil && !vmserrors.MessageInhibited(err) {
			buf.WriteString("%" + err.Error() + "\n")
		}

		return strings.ReplaceAll(buf.String(), "\r", "")
	}

	dir, err := filepath.Abs(filepath.Join("..", "..", "testdata", "sel139"))
	if err != nil {
		t.Fatal(err)
	}

	dsk := filepath.Join(t.TempDir(), "sel139.dsk")

	// A queue database of its own, for SUBMIT's cases.
	queues := filepath.Join(t.TempDir(), "queues.json")
	c.QueueFile = queues
	c.RTL.System.SetQueueFile(queues)

	dispatch(`INITIALIZE/CONTAINER "` + dsk + `" /DEVICE=RD53 SEL139`)
	dispatch(`MOUNT/WRITE DUA5 "` + dsk + `"`)
	dispatch("CREATE/DIRECTORY DUA5:[SEL139LOG]")

	for _, name := range []string{"sel139.com", "sel139b.com", "sel139t.com"} {
		src := filepath.Join(dir, name)
		if out := dispatch(`COPY "` + src + `"/HOST DUA5:[000000]` + strings.ToUpper(name) + "/QUIET"); out != "" {
			t.Fatalf("COPY %s: %s", name, out)
		}
	}

	dispatch("SET PROCESS/PRIVILEGES=ALL")

	if out := dispatch("START/QUEUE/MANAGER"); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
		t.Fatalf("START/QUEUE/MANAGER: %s", out)
	}
	dispatch(`SEL_WAIT == "00:00:00.05"`)

	out := dispatch("@DUA5:[000000]SEL139")
	if !strings.Contains(out, "SEL139 finished; the log is") {
		t.Fatalf("SEL139 didn't finish:\n%s", out)
	}

	log := dispatch("TYPE DUA5:[SEL139LOG]SEL139.LOG")

	terminal := dispatch("@DUA5:[000000]SEL139T")

	if name := os.Getenv("SEL139_DUMP"); name != "" {
		if err := os.WriteFile(name, []byte(log+"\n######## TERMINAL\n"+terminal), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if !strings.Contains(log, "SEL139 FINISHED") {
		t.Errorf("SEL139.LOG doesn't reach its end:\n%.3000s", log)
	}

	if !strings.Contains(terminal, "SEL139T FINISHED") {
		t.Errorf("SEL139T doesn't reach its end:\n%.3000s", terminal)
	}

	// Every case ran, and each is followed by its status.
	gen, err := os.ReadFile(filepath.Join(dir, "sel139.com"))
	if err != nil {
		t.Fatal(err)
	}

	caseLine := regexp.MustCompile(`#### CASE ([A-Z][0-9]+):`)
	for _, m := range caseLine.FindAllStringSubmatch(string(gen), -1) {
		if !strings.Contains(log, "#### CASE "+m[1]+":") {
			t.Errorf("SEL139.LOG lacks case %s", m[1])
		}
	}

	if n, want := strings.Count(log, "\nSTATUS %X"), len(caseLine.FindAllString(string(gen), -1)); n != want {
		t.Errorf("SEL139.LOG has %d status lines, want %d", n, want)
	}

	// The probe's own lines are right: no undefined symbol or label, no
	// file left over from a case, each build's marks set.
	for _, bad := range []string{"UNDSYM", "USGOTO", "NOLBLS", "LEFTOVER", "IVSYMB"} {
		for _, text := range []string{log, terminal} {
			if i := strings.Index(text, bad); i >= 0 {
				t.Errorf("the probe says %s: %.300s", bad, text[max(0, i-200):])
			}
		}
	}

	for _, mark := range []string{"MARK TA ", "MARK TB ", "MARK TC ", "MARK TD "} {
		if !strings.Contains(log, mark) {
			t.Errorf("SEL139.LOG lacks %q", mark)
		}
	}
}
