package console_test

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/console"
	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// TestSel139Probe runs Phase 139's probe (testdata/sel139) on govax and
// holds each case to VMS 7.1's answer (sel139oracle_test.go). It began as
// the probe's rehearsal, so that a VAX round wasn't lost to a mistake in
// its own DCL: SEL139.COM's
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

	c, buf, dispatch, dir := sel139Volume(t)

	out := dispatch("@DUA1:[000000]SEL139")
	if !strings.Contains(out, "SEL139 finished; the log is") {
		t.Fatalf("SEL139 didn't finish:\n%s", out)
	}

	log := dispatch("TYPE DUA1:[SEL139LOG]SEL139.LOG")

	// The /CONFIRM cases, answered as the author answered VMS's.
	vmsLog, err := os.ReadFile(filepath.Join(dir, "vax", "sel139.log"))
	if err != nil {
		t.Fatal(err)
	}

	vmsTerminal, err := os.ReadFile(filepath.Join(dir, "vax", "terminal.log"))
	if err != nil {
		t.Fatal(err)
	}

	c.In = &sel139Terminal{out: buf, answers: sel139Answers(string(vmsTerminal))}

	terminal := dispatch("@DUA1:[000000]SEL139T")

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

	// The oracle: each case as VMS 7.1 answered it.
	compareSel139(t, "SEL139.LOG", string(vmsLog), log, sel139Known)
	compareSel139(t, "SEL139T", string(vmsTerminal), terminal, sel139Known)
}

// sel139Start is when VMS's run of the probe began (vax/sel139.log).
var sel139Start = time.Date(2026, 12, 3, 11, 28, 57, 0, time.Local)

// sel139Volume is a console with testdata/sel139's volume mounted on DUA1,
// as its exchange volume is on the VAX, every procedure on it, the
// queue manager started, and SYSTEM's privileges; dispatch runs a line
// and returns what it showed.
func sel139Volume(t *testing.T) (*console.Console, *bytes.Buffer, func(string) string, string) {
	t.Helper()

	// A clock that runs as the host's: F$TIME's marks must be the clock RMS
	// dates the files by. The deterministic clock (which WAIT moves on)
	// keeps close to it here, but drifts by the host time commands take.
	setSetting(t, "vax.hardware.clock", "true")

	c, buf := scheduledConsole(t, longQuantum, brbSelf)

	// The clock starts when VMS's run did: the probe asks what has expired
	// by TODAY, of a file that expires in 2030. The boot and the login,
	// which the console dated by the host, go with it, for /SINCE=LOGIN
	// and BOOT.
	began := time.Now()
	c.RTL.System.Clock = func() uint64 { return vmsdef.Time(sel139Start.Add(time.Since(began))) }
	c.RTL.System.BootTime = vmsdef.Time(sel139Start)
	c.RTL.Process.LoginTime = vmsdef.Time(sel139Start)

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
	dispatch(`MOUNT/WRITE DUA1 /CONTAINER="` + dsk + `"`)
	dispatch("CREATE/DIRECTORY DUA1:[SEL139LOG]")

	for _, name := range []string{"sel139.com", "sel139b.com", "sel139t.com", "sel139c.com"} {
		src := filepath.Join(dir, name)
		if out := dispatch(`COPY "` + src + `"/HOST DUA1:[000000]` + strings.ToUpper(name) + "/QUIET"); out != "" {
			t.Fatalf("COPY %s: %s", name, out)
		}
	}

	dispatch("SET PROCESS/PRIVILEGES=ALL")

	// The probe's terminal had 132 columns, and the queue displays wrap
	// their lines at the terminal's width.
	dispatch("SET TERMINAL/WIDTH=132")

	if out := dispatch("START/QUEUE/MANAGER"); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
		t.Fatalf("START/QUEUE/MANAGER: %s", out)
	}
	dispatch(`SEL_WAIT == "00:00:00.05"`)

	return c, buf, dispatch, dir
}

// TestSel139Round2 rehearses the probe's round 2 (testdata/sel139's
// SEL139C.COM) on govax, so that a VAX round isn't lost to a mistake in
// its own DCL: it reaches its end with every case run and its status
// written, and no undefined symbol, missing label, or leftover file
// appears. govax answers many of its cases otherwise than VMS will: that
// is what the round asks. SEL139C_DUMP names a file to write the log to.
func TestSel139Round2(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	if testing.Short() {
		t.Skip("the probe's whole run is long")
	}

	_, _, dispatch, dir := sel139Volume(t)

	out := dispatch("@DUA1:[000000]SEL139C")
	if !strings.Contains(out, "SEL139C finished; the log is") {
		t.Fatalf("SEL139C didn't finish:\n%s", out)
	}

	log := dispatch("TYPE DUA1:[SEL139LOG]SEL139C.LOG")

	if name := os.Getenv("SEL139C_DUMP"); name != "" {
		if err := os.WriteFile(name, []byte(log), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if !strings.Contains(log, "SEL139C FINISHED") {
		t.Errorf("SEL139C.LOG doesn't reach its end:\n%.3000s", log)
	}

	gen, err := os.ReadFile(filepath.Join(dir, "sel139c.com"))
	if err != nil {
		t.Fatal(err)
	}

	caseLine := regexp.MustCompile(`#### CASE ([A-Z][0-9]+):`)
	for _, m := range caseLine.FindAllStringSubmatch(string(gen), -1) {
		if !strings.Contains(log, "#### CASE "+m[1]+":") {
			t.Errorf("SEL139C.LOG lacks case %s", m[1])
		}
	}

	if n, want := strings.Count(log, "\nSTATUS %X"), len(caseLine.FindAllString(string(gen), -1)); n != want {
		t.Errorf("SEL139C.LOG has %d status lines, want %d", n, want)
	}

	for _, bad := range []string{"UNDSYM", "USGOTO", "NOLBLS", "LEFTOVER", "IVSYMB"} {
		if i := strings.Index(log, bad); i >= 0 {
			t.Errorf("the probe says %s: %.300s", bad, log[max(0, i-200):])
		}
	}

	// The oracle: each case as VMS 7.1 answered it.
	vmsLog, err := os.ReadFile(filepath.Join(dir, "vax", "sel139c.log"))
	if err != nil {
		t.Fatal(err)
	}

	compareSel139(t, "SEL139C.LOG", string(vmsLog), log, sel139cKnown)
}
