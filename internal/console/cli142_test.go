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

// Phase 142's oracle (docs/planning/PHASE-142 - DCL API support.md, Part
// B and subtask 13): govax's run of testdata/cli142's CLI142.COM, held
// case by case to VMS 7.1's (vax/cli142.log). CLI142_DUMP names a file to
// write govax's log to; CLI142_ALL shows the known cases' differences too.

// cli142CaseLine matches a case's heading line, "#### CASE A01: title".
var cli142CaseLine = regexp.MustCompile(`^#### CASE ([A-Z][0-9]+[A-Z]?):`)

// cli142Normal are the rewrites that make govax's log and VMS's alike
// where they differ only by when and where they ran: a time (each run's
// own), a STATUS line's hex, a file's size, date, and version in a
// listing, the device the volume is on, the node, a job's entry.
var cli142Normal = []struct {
	re   *regexp.Regexp
	with string
}{
	{regexp.MustCompile(`\d{1,2}-[A-Z]{3}-\d{4}( \d\d:\d\d(:\d\d\.\d\d)?)?`), `<time>`},
	// A time's length is one more on the 10th to the 31st than on the
	// first nine days of a month.
	{regexp.MustCompile(`retlen=[0-9A-F]{4} ("[^"]*<time>)`), "retlen=nnnn $1"},
	{regexp.MustCompile(`_?[A-Z0-9]*\$?DUA\d:`), "DEV:"},
	{regexp.MustCompile(`entry \d+\)`), "entry n)"},
	// A batch job's accounting, each system's own.
	{regexp.MustCompile(`^( *(Buffered I/O count|Direct I/O count|Page faults|Charged CPU time|Peak working set size|Peak page file size|Elapsed time):?) .*$`), "$1 n"},
}

// cli142Cases cuts log into its cases, each the lines after its heading
// up to the next case or section, normalized, the procedure's own
// bookkeeping lines (its comments, the case headings' WRITEs, its STATUS
// WRITEs' commands) left out.
func cli142Cases(log string) map[string][]string {
	cases := map[string][]string{}
	id := ""

	for line := range strings.SplitSeq(strings.ReplaceAll(log, "\r", ""), "\n") {
		line = strings.TrimRight(line, " ")

		if strings.HasPrefix(line, "######## ") {
			id = ""

			continue
		}

		if m := cli142CaseLine.FindStringSubmatch(line); m != nil {
			id = m[1]
			cases[id] = []string{}

			continue
		}

		if id == "" || line == "" || line == "$" || strings.HasPrefix(line, "$ !") ||
			strings.HasPrefix(line, `$ WRITE SYS$OUTPUT "#### CASE`) ||
			strings.HasPrefix(line, `$ WRITE SYS$OUTPUT "STATUS`) ||
			strings.HasPrefix(line, "$ S = $STATUS") {
			continue
		}

		// A one-digit day's padding blank goes first (testproc.UnpadDay), so a
		// date's column is the same on any day of the month.
		line = testproc.UnpadDay(line)

		for _, n := range cli142Normal {
			line = n.re.ReplaceAllString(line, n.with)
		}

		cases[id] = append(cases[id], line)
	}

	return cases
}

// cli142Known are the cases where govax still answers otherwise than VMS
// 7.1, each with why. The test holds every other case to VMS's, and these
// to still differing, so that one govax comes to answer rightly is taken
// off the list.
var cli142Known = map[string]string{
	// The CLI$ routines are govax's CLI$INTERFACE module, not
	// STARLET.OLB's (Decision 6), and the table SET COMMAND/OBJECT writes
	// is govax's format (Decision 8): the maps' modules and sizes, and the
	// object's.
	"L01": "govax's CLI$INTERFACE module in the map",
	"L02": "the size of govax's table object",
	"L03": "govax's CLI$INTERFACE module and table in the map",
	// The listing's heading names govax's utility, not VMS's.
	"C01": "the listing heading's utility",
	// SET COMMAND/TABLE=file is refused (the review's answer 2).
	"C12": "/TABLE=file refused",
	// The probe's own line: QT/DELTA=1- ends in "-", so DCL continued it
	// with the next line, on VMS and on govax (round 2 asks it again).
	"T12": "QT/DELTA=1- continued by the next line",
	// The replay has no system volume: SYS$SYSTEM, where a verb with no
	// IMAGE clause is looked for, isn't there, so govax looks where RUN
	// would.
	"I06": "no SYS$SYSTEM in the replay",
}

// cli142Volume makes the probe's volume, as the exchange volume is, on
// DUA1, with SYS$BATCH started, and returns what dispatches a command and
// the probe's directory.
func cli142Volume(t *testing.T) (func(string) string, string) {
	t.Helper()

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

	dir, err := filepath.Abs(filepath.Join("..", "..", "testdata", "cli142"))
	if err != nil {
		t.Fatal(err)
	}

	dsk := filepath.Join(t.TempDir(), "cli142.dsk")
	dispatch(`INITIALIZE/CONTAINER "` + dsk + `" /DEVICE=RD53 CLI142`)
	dispatch(`MOUNT/WRITE DUA1 /CONTAINER="` + dsk + `"`)
	dispatch("CREATE/DIRECTORY DUA1:[CLI142]")
	dispatch("CREATE/DIRECTORY DUA1:[CLI142LOG]")

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}

	for _, e := range entries {
		name := e.Name()

		var to string

		switch {
		case name == "cli142.com" || name == "cli142t.com" || strings.HasPrefix(name, "cli142r2"):
			to = "DUA1:[000000]"
		case strings.HasSuffix(name, ".com") || strings.HasSuffix(name, ".mar") || strings.HasSuffix(name, ".cld"):
			to = "DUA1:[CLI142]"
		default:
			continue
		}

		if out := dispatch(`COPY "` + filepath.Join(dir, name) + `"/HOST ` + to + strings.ToUpper(name) + "/QUIET"); out != "" {
			t.Fatalf("COPY %s: %s", name, out)
		}
	}

	dispatch("SET PROCESS/PRIVILEGES=ALL")

	// SYS$BATCH, started, for the BATCH clause's cases (B01 to B03), with
	// a queue database of its own.
	queues := filepath.Join(t.TempDir(), "queues.json")
	c.QueueFile = queues
	c.RTL.System.SetQueueFile(queues)

	for _, line := range []string{"START/QUEUE/MANAGER", "INITIALIZE/QUEUE/BATCH SYS$BATCH", "START/QUEUE SYS$BATCH"} {
		if out := dispatch(line); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Fatalf("%s: %s", line, out)
		}
	}

	return dispatch, dir
}

// TestCli142Probe runs CLI142.COM on a volume made as the exchange volume
// is, and holds its log to VMS 7.1's.
func TestCli142Probe(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	if testing.Short() {
		t.Skip("the probe's whole run is long")
	}

	dispatch, dir := cli142Volume(t)

	out := dispatch("@DUA1:[000000]CLI142")
	if !strings.Contains(out, "CLI142 finished; the log is") {
		t.Fatalf("CLI142 didn't finish:\n%s", out)
	}

	log := dispatch("TYPE DUA1:[CLI142LOG]CLI142.LOG")

	if name := os.Getenv("CLI142_DUMP"); name != "" {
		if err := os.WriteFile(name, []byte(log), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	vms, err := os.ReadFile(filepath.Join(dir, "vax", "cli142.log"))
	if err != nil {
		t.Fatal(err)
	}

	compareCli142(t, "round 1", string(vms), log, cli142Known)
}

// TestCli142Round2 rehearses the probe's round 2 (CLI142R2.COM) on govax,
// so that a VAX round isn't lost to a mistake in its own DCL: it reaches
// its end with every case run and its status written, and no undefined
// symbol or label appears. govax answers some of its cases otherwise than
// VMS will: that is what the round asks. CLI142R2_DUMP names a file to
// write its log to.
func TestCli142Round2(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	if testing.Short() {
		t.Skip("the probe's whole run is long")
	}

	dispatch, dir := cli142Volume(t)

	// Round 2 follows round 1, whose files it uses.
	if out := dispatch("@DUA1:[000000]CLI142"); !strings.Contains(out, "CLI142 finished") {
		t.Fatalf("CLI142 didn't finish:\n%s", out)
	}

	dispatch(`CLI142_WAIT == "00:00:00.05"`)

	out := dispatch("@DUA1:[000000]CLI142R2")
	if !strings.Contains(out, "CLI142R2 finished; the log is") {
		t.Fatalf("CLI142R2 didn't finish:\n%s", out)
	}

	log := dispatch("TYPE DUA1:[CLI142LOG]CLI142R2.LOG")

	if name := os.Getenv("CLI142R2_DUMP"); name != "" {
		if err := os.WriteFile(name, []byte(log), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if !strings.Contains(log, "CLI142R2 FINISHED") {
		t.Errorf("CLI142R2.LOG doesn't reach its end:\n%.3000s", log)
	}

	gen, err := os.ReadFile(filepath.Join(dir, "cli142r2.com"))
	if err != nil {
		t.Fatal(err)
	}

	for _, m := range regexp.MustCompile(`#### CASE ([A-Z][0-9]+):`).FindAllStringSubmatch(string(gen), -1) {
		if !strings.Contains(log, "#### CASE "+m[1]+":") {
			t.Errorf("CLI142R2.LOG lacks case %s", m[1])
		}
	}

	for _, bad := range []string{"UNDSYM", "USGOTO", "NOLBLS", "IVSYMB"} {
		if i := strings.Index(log, bad); i >= 0 {
			t.Errorf("round 2 says %s: %.300s", bad, log[max(0, i-200):])
		}
	}

	// The oracle: each case as VMS 7.1 answered it (vax/cli142r2.log).
	vms, err := os.ReadFile(filepath.Join(dir, "vax", "cli142r2.log"))
	if err != nil {
		t.Fatal(err)
	}

	compareCli142(t, "round 2", string(vms), log, cli142r2Known)
}

// cli142r2Known are round 2's cases where govax still answers otherwise
// than VMS 7.1, each with why, as cli142Known.
var cli142r2Known = map[string]string{
	// The listing's heading names govax's utility, not VMS's (as round 1's
	// C01); its pages and times are VMS's.
	"R26": "the listing heading's utility",
	"R27": "the listing heading's utility, and the rehearsal's shorter WAIT",
}

// compareCli142 holds govax's log to VMS's, case by case: every case of
// VMS's log answered as VMS did, but known's, which must still differ.
func compareCli142(t *testing.T, which, vms, govax string, known map[string]string) {
	t.Helper()

	want, got := cli142Cases(vms), cli142Cases(govax)

	for id, lines := range want {
		mine, ok := got[id]
		if !ok {
			t.Errorf("%s: govax's log lacks case %s", which, id)

			continue
		}

		same := strings.Join(mine, "\n") == strings.Join(lines, "\n")
		_, isKnown := known[id]

		if isKnown && os.Getenv("CLI142_ALL") != "" {
			isKnown = false
		}

		switch {
		case !same && !isKnown:
			t.Errorf("%s, case %s:\n--- govax\n%s\n--- VMS 7.1\n%s", which, id, strings.Join(mine, "\n"), strings.Join(lines, "\n"))
		case same && isKnown:
			t.Errorf("%s, case %s now answers as VMS did: take it off the known list (%s)", which, id, known[id])
		}
	}
}
