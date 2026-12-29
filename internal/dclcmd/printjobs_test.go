package dclcmd_test

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/hostprint"
)

// Printing (docs/planning/PHASE-161 - print queues.md, subtask 11): a
// print job's files laid out by the symbiont, written to the printer's
// queue directory, and printed by its host command, here a runner that
// keeps each host file's name and text and prints nothing (Decision 15).

// capture is a print runner that keeps what each command printed.
type capture struct {
	mu      sync.Mutex
	printed []printed
	results []hostprint.Result // how the commands to come end, in order

	// gate, when set, holds each command until it is closed: a command
	// still printing.
	gate chan struct{}
}

// printed is one host file a command printed.
type printed struct {
	name, text, command string
}

// Run keeps the host file in the queue directory, the only one there
// while its command runs, and ends as the next of results says.
func (c *capture) Run(_ context.Context, _, dir, command string) hostprint.Result {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.gate != nil {
		c.mu.Unlock()
		<-c.gate
		c.mu.Lock()
	}

	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		b, _ := os.ReadFile(filepath.Join(dir, e.Name()))
		if strings.Contains(command, e.Name()) {
			c.printed = append(c.printed, printed{name: e.Name(), text: string(b), command: command})
		}
	}

	if len(c.results) == 0 {
		return hostprint.Result{Started: true}
	}

	r := c.results[0]
	c.results = c.results[1:]

	return r
}

// files are the host files' names, in the order printed.
func (c *capture) files() []string {
	c.mu.Lock()
	defer c.mu.Unlock()

	var names []string
	for _, p := range c.printed {
		names = append(names, p.name)
	}

	return names
}

// printSystem is a System with a printer queue PQ on LPA0:, started, its
// host files in a directory of the test's, printed by a capture.
func printSystem(t *testing.T) (*consoletest.System, *capture, string) {
	t.Helper()

	s := queueSystem(t)
	dir := filepath.Join(t.TempDir(), "queue")
	c := &capture{}

	s.Console.RTL.System.PrintHost = corevms.PrintHost{
		Settings: func(key string) string {
			switch key {
			case hostprint.DefaultKey(hostprint.FieldQueue):
				return dir
			case hostprint.DefaultKey(hostprint.FieldCommand):
				return "cat %FILE%"
			}

			return ""
		},
		Runner: c,
		GOOS:   "linux",
	}

	s.WriteText("[000000]SHORT.TXT", "First line", "Second line, Mixed Case", "Third line")
	s.WriteText("[000000]OTHER.LIS", "Other file")
	s.Quietly("SET DEFAULT DUA0:[000000]", "INITIALIZE/QUEUE/ON=LPA0:/START PQ")

	return s, c, dir
}

// entryOf is the entry number PRINT's message gave.
func entryOf(t *testing.T, out string) string {
	t.Helper()

	m := regexp.MustCompile(`entry (\d+)`).FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("no entry in %q", out)
	}

	return m[1]
}

// printAndWait prints with command and waits for the job's end.
func printAndWait(t *testing.T, s *consoletest.System, command string) string {
	t.Helper()

	out := s.Run(command)
	entry := entryOf(t, out)
	s.Run("SYNCHRONIZE/ENTRY=" + entry)

	return entry
}

func TestPrintJobPrints(t *testing.T) {
	t.Parallel()

	s, c, dir := printSystem(t)

	printAndWait(t, s, "PRINT/QUEUE=PQ SHORT.TXT")

	if got := c.files(); !slices.Equal(got, []string{"PQ-SHORT.TXT"}) {
		t.Fatalf("host files %q", got)
	}

	// LPA0: prints upper case here, as VMS's did (printerSystem); the
	// job's last form feed is left off.
	if want := "FIRST LINE\nSECOND LINE, MIXED CASE\nTHIRD LINE\n"; c.printed[0].text != want {
		t.Errorf("text %q, want %q", c.printed[0].text, want)
	}

	if !strings.HasPrefix(c.printed[0].command, "cat ") {
		t.Errorf("command %q", c.printed[0].command)
	}

	// A command that succeeded leaves no host file.
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("queue directory holds %d files", len(entries))
	}

	if out := s.Run("SHOW QUEUE PQ"); strings.Contains(out, "SHORT") {
		t.Errorf("job still queued:\n%s", out)
	}
}

func TestPrintJobFilesAndCopies(t *testing.T) {
	t.Parallel()

	s, c, _ := printSystem(t)

	printAndWait(t, s, "PRINT/QUEUE=PQ/JOB_COUNT=2/FLAG SHORT.TXT,OTHER.LIS")

	// A host file for each file of each copy, in order.
	want := []string{"PQ-SHORT.TXT", "PQ-OTHER.LIS", "PQ-SHORT.TXT", "PQ-OTHER.LIS"}
	if got := c.files(); !slices.Equal(got, want) {
		t.Fatalf("host files %q, want %q", got, want)
	}

	// Each begins with its flag page's border, the file letter A, B, C, D.
	for i, p := range c.printed {
		if letter := string(rune('A' + i)); !strings.HasPrefix(p.text, strings.Repeat(letter, 10)) {
			t.Errorf("file %d begins %q", i, p.text[:min(20, len(p.text))])
		}
	}
}

func TestPrintJobFails(t *testing.T) {
	t.Parallel()

	s, c, dir := printSystem(t)
	c.results = []hostprint.Result{{Started: true, Status: 3, ErrorLine: "lp: no such printer"}}

	entry := printAndWait(t, s, "PRINT/QUEUE=PQ/RETAIN=ERROR SHORT.TXT,OTHER.LIS")

	// The job ends at the first failure, its host file kept.
	if got := c.files(); !slices.Equal(got, []string{"PQ-SHORT.TXT"}) {
		t.Errorf("host files %q", got)
	}

	if _, err := os.Stat(filepath.Join(dir, "PQ-SHORT.TXT")); err != nil {
		t.Errorf("host file not kept: %v", err)
	}

	out := s.Run("SHOW ENTRY " + entry)
	if !strings.Contains(out, "Retained on error") || !strings.Contains(out, "%GOVAX-E-PRINTFAIL, host print command failed\n") {
		t.Errorf("SHOW ENTRY:\n%s", out)
	}
}

func TestPrintJobFileGone(t *testing.T) {
	t.Parallel()

	s, c, _ := printSystem(t)
	s.Quietly("STOP/QUEUE/NEXT PQ")

	entry := entryOf(t, s.Run("PRINT/QUEUE=PQ/RETAIN=ERROR SHORT.TXT"))
	s.Quietly("DELETE SHORT.TXT;*", "START/QUEUE PQ")
	s.Run("SYNCHRONIZE/ENTRY=" + entry)

	// The error prints in place of the file, and is the job's.
	if got := c.files(); len(got) != 1 || !strings.Contains(c.printed[0].text, "%PSM-E-OPENIN, ERROR OPENING") {
		t.Fatalf("printed %+v", c.printed)
	}

	out := s.Run("SHOW ENTRY " + entry)
	if !strings.Contains(out, "%PSM-E-OPENIN") || !strings.Contains(out, "-SYSTEM-W-NOSUCHFILE") {
		t.Errorf("SHOW ENTRY:\n%s", out)
	}
}

func TestPrintJobDeletesAndNotifies(t *testing.T) {
	t.Parallel()

	s, _, _ := printSystem(t)

	out := s.Run("PRINT/QUEUE=PQ/DELETE/NOTIFY OTHER.LIS")
	entry := entryOf(t, out)
	out = s.Run("SYNCHRONIZE/ENTRY=" + entry)

	if !strings.Contains(out, "Job OTHER (queue PQ, entry "+entry+") completed") {
		t.Errorf("no notice:\n%s", out)
	}

	if out := s.Run("DIRECTORY OTHER.LIS"); !strings.Contains(out, "no files found") && !strings.Contains(out, "FNF") {
		t.Errorf("OTHER.LIS not deleted:\n%s", out)
	}
}

func TestPrintJobEndedWhilePrinting(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		end  string // the command that ends the job
		want string // what SHOW ENTRY then shows, "" for no job
	}{
		{"STOP/QUEUE/ABORT PQ", "%JBC-F-JOBABORT"},
		{"DELETE/ENTRY=%s", ""},
	} {
		s, c, _ := printSystem(t)
		c.gate = make(chan struct{})

		entry := entryOf(t, s.Run("PRINT/QUEUE=PQ/RETAIN=ERROR SHORT.TXT,OTHER.LIS"))

		if out := s.Run("SHOW QUEUE PQ"); !strings.Contains(out, "Printing") && !strings.Contains(out, "Executing") {
			t.Errorf("%s: not printing:\n%s", tc.end, out)
		}

		end := tc.end
		if strings.Contains(end, "%s") {
			end = strings.ReplaceAll(end, "%s", entry)
		}

		s.Quietly(end)

		// The command running is left to finish; the job's next file
		// isn't printed.
		close(c.gate)
		s.Run("SYNCHRONIZE/ENTRY=" + entry)

		if got := c.files(); !slices.Equal(got, []string{"PQ-SHORT.TXT"}) {
			t.Errorf("%s: host files %q", tc.end, got)
		}

		out := s.Run("SHOW ENTRY " + entry)
		if tc.want == "" && !strings.Contains(out, "NOSUCHJOB") && !strings.Contains(out, "NOSUCHENT") ||
			tc.want != "" && !strings.Contains(out, tc.want) {
			t.Errorf("%s: SHOW ENTRY:\n%s", tc.end, out)
		}
	}
}

func TestPrintJobOperator(t *testing.T) {
	t.Parallel()

	s, c, _ := printSystem(t)

	out := s.Run(`PRINT/QUEUE=PQ/NAME=P86/OPERATOR="P86 operator request" SHORT.TXT`)

	// VMS 7.1's P86: the request as the job starts, which prints at once.
	want := "Message from user QUEUE_MANAGE on GOVAX\n" +
		"%JBC-I-REQUEST, service required on queue PQ for job P86 user SYSTEM\nP86 operator request\n"
	if !strings.Contains(strings.ReplaceAll(out, "\r", ""), want) {
		t.Errorf("PRINT/OPERATOR:\n%s", out)
	}

	s.Run("SYNCHRONIZE/ENTRY=" + entryOf(t, out))

	if got := c.files(); len(got) != 1 {
		t.Errorf("host files %q", got)
	}
}

// TestPrintDirect is writing to the printer directly (subtask 12): COPY,
// OPEN/WRITE, and a program's /OUTPUT each make a host file named for
// the device and the file, with the records alone, as VMS 7.1's direct
// writes printed (testdata/prt161's SETUP and M01); a started queue
// holds the device, so a process without SHARE is refused as VMS 7.1
// refused it (M11).
func TestPrintDirect(t *testing.T) {
	t.Parallel()

	s, c, _ := printSystem(t)

	// The queue's symbiont holds the printer (M12's SHOW DEVICE/FULL).
	if out := s.Run("SHOW DEVICE/FULL LPA0:"); !strings.Contains(out, "is online, allocated,") ||
		!strings.Contains(out, `Owner process       "SYMBIONT_1"`) {
		t.Errorf("SHOW DEVICE/FULL:\n%s", out)
	}

	steps := []struct{ command, want string }{
		{"COPY SHORT.TXT LPA0:", ""},
		{"SHOW SYMBOL $STATUS", `  $STATUS == "%X00000001"` + "\n"},
		{"OPEN/WRITE P LPA0:", ""},
		{`WRITE P "hello"`, ""},
		{"CLOSE P", ""},
		{"SHOW SYMBOL $STATUS", `  $STATUS == "%X00010001"` + "\n"},
		{"TYPE/OUTPUT=LPA0: OTHER.LIS", ""},
		{"SHOW SYMBOL $STATUS", `  $STATUS == "%X10000001"` + "\n"},
		{"SET PROCESS/PRIVILEGE=NOSHARE", ""},
		{"COPY SHORT.TXT LPA0:", "%COPY-E-OPENOUT, error opening LPA0:[000000].; as output\n" +
			"-RMS-E-DNR, device not ready, not mounted, or unavailable\n"},
		{"SHOW SYMBOL $STATUS", `  $STATUS == "%X106710A2"` + "\n"},
		{"OPEN/WRITE P LPA0:", "%DCL-E-OPENOUT, error opening LPA0:[000000].; as output\n" +
			"-RMS-E-DNR, device not ready, not mounted, or unavailable\n"},
		{"SHOW SYMBOL $STATUS", `  $STATUS == "%X10018272"` + "\n"},
		{"ALLOCATE LPA0:", "%SYSTEM-W-DEVALLOC, device already allocated to another user\n"},
		// Without a queue on it, the printer is anyone's.
		{"STOP/QUEUE/NEXT PQ", ""},
		{`OPEN/WRITE P LPA0:REPORT.LIS`, ""},
		{`WRITE P "after the queue stopped"`, ""},
		{"CLOSE P", ""},
	}

	for _, st := range steps {
		if got := s.Run(st.command); got != st.want {
			t.Errorf("%s:\n got %q\nwant %q", st.command, got, st.want)
		}
	}

	s.Run("WAIT 0:0:1") // the job controller's look at the commands

	want := []printed{
		{name: "LPA0-SHORT.TXT", text: "\nFIRST LINE\nSECOND LINE, MIXED CASE\nTHIRD LINE\n"},
		{name: "LPA0-OUTPUT", text: "\nHELLO\n"},
		{name: "LPA0-TYPE.LIS", text: "\nOTHER FILE\n"},
		{name: "LPA0-REPORT.LIS", text: "\nAFTER THE QUEUE STOPPED\n"},
	}

	if len(c.printed) != len(want) {
		t.Fatalf("printed %+v", c.printed)
	}

	// Each direct print's host command runs on its own, so under load
	// they may finish in another order: compare them by name.
	got := slices.Clone(c.printed)
	byName := func(a, b printed) int { return strings.Compare(a.name, b.name) }
	slices.SortFunc(got, byName)
	slices.SortFunc(want, byName)

	for i, w := range want {
		if got[i].name != w.name || got[i].text != w.text {
			t.Errorf("host file %d: %s %q, want %s %q", i, got[i].name, got[i].text, w.name, w.text)
		}
	}

	if out := s.Run("SHOW DEVICE/FULL LPA0:"); strings.Contains(out, "SYMBIONT") {
		t.Errorf("a stopped queue still holds the printer:\n%s", out)
	}
}

// TestPrintUtilityOutput is a Go utility's /OUTPUT to a printer
// (docs/planning/PHASE-211 - deviations round.md, subtask 5). The
// listing's records are printed as a direct write's are, in a host file
// named for the device and the file: the name that /OUTPUT gives after
// the device, or the utility's default name when it gives none. A
// process that may not write to the printer (a started queue holds it,
// and the process hasn't SHARE) is refused with RMS$_DNR, as its COPY and
// OPEN are.
func TestPrintUtilityOutput(t *testing.T) {
	t.Parallel()

	s, c, _ := printSystem(t)

	steps := []struct{ command, want string }{
		{"DIRECTORY/OUTPUT=LPA0: SHORT.TXT", ""},
		{"DIRECTORY/OUTPUT=LPA0:LIST.TXT SHORT.TXT", ""},
		{"SHOW USERS/OUTPUT=LPA0:WHO", ""},
		{"DIFFERENCES/OUTPUT=LPA0: SHORT.TXT OTHER.LIS", ""},
		{"DUMP/OUTPUT=LPA0: SHORT.TXT", ""},
		{"SET PROCESS/PRIVILEGE=NOSHARE", ""},
		{"DIRECTORY/OUTPUT=LPA0: SHORT.TXT", "%DIRECT-F-OPENOUT, error opening LPA0:[000000]DIRECTORY.LIS; as output\n" +
			"-RMS-E-DNR, device not ready, not mounted, or unavailable\n"},
	}

	for _, st := range steps {
		if got := s.Run(st.command); got != st.want {
			t.Errorf("%s:\n got %q\nwant %q", st.command, got, st.want)
		}
	}

	s.Run("WAIT 0:0:1") // the job controller's look at the commands

	// The test's printer has no lowercase, so its text is in capitals.
	listing := "\n\nDIRECTORY DUA0:[000000]\n\nSHORT.TXT;1         \n\nTOTAL OF 1 FILE.\n"
	want := map[string]string{
		"LPA0-DIRECTORY.LIS": listing,
		"LPA0-LIST.TXT":      listing,
		"LPA0-WHO.LIS":       "TOTAL NUMBER OF USERS = 1",
		"LPA0-SHORT.DIF":     "FILE DUA0:[000000]SHORT.TXT;1\n",
		"LPA0-SHORT.DMP":     "DUMP OF FILE DUA0:[000000]SHORT.TXT;1 ON ",
	}

	if len(c.printed) != len(want) {
		t.Fatalf("printed %d files, want %d: %+v", len(c.printed), len(want), c.printed)
	}

	for _, p := range c.printed {
		w, ok := want[p.name]

		switch {
		case !ok:
			t.Errorf("an unexpected host file %s: %q", p.name, p.text)
		case w == listing && p.text != w:
			t.Errorf("%s: %q, want %q", p.name, p.text, w)
		case !strings.Contains(p.text, w):
			t.Errorf("%s: want %q in %q", p.name, w, p.text)
		}
	}
}
