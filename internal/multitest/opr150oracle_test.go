package multitest_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/uaf"
)

// The Phase 150 oracle (docs/planning/PHASE-150 - operators and
// users.md, subtask 10): the opr150 probe's script, and tt143's cases
// E01, G01, G02, and H02, typed at a multiuser govax's console as the
// probe's driver typed them at VMS 7.1's, and what govax sends the
// terminal compared with what VMS sent, one SEND at a time.
//
// The driver (testdata/tt143/ttprobe.py) types a SEND's keys once the
// WAITs before it have seen their text, and the SLEEPs have passed; its
// log is every byte VMS sent, with a marker line before each case and
// each SEND. The replay types each SEND the same way (Line.KeysWhen),
// once the machine is idle too, a SLEEP being cut short when nothing is
// pending that takes the host's time (oracleReplay.pending). So each SEND has a piece of
// output on each side: what the terminal was sent from its keys to the
// next SEND's.
//
// Both pieces are brought to one convention first: NUL fill characters
// and carriage returns go, the node is GOVAX, and what differs from run
// to run is masked (oracleMasks): times of day and dates, Ctrl/T's
// counts, the batch jobs' accounting, the operator log's version. The
// pieces that still differ are oracleDifferences', each with the reason.

// oracleProbe is the opr150 probe's directory, from this package's.
var oracleProbe = filepath.Join("..", "..", "testdata", "opr150")

// oracleStep is one statement of a probe's script: SEND, SENDF, WAIT,
// WAITRE, WAITOR, or SLEEP, with its string or its time (in
// milliseconds), and a WAITOR's keys.
type oracleStep struct {
	op   string
	text string
	ms   int
	keys string
}

// oracleCase is one CASE of a script: its id and its statements.
type oracleCase struct {
	id    string
	steps []oracleStep
}

// oracleScript reads a probe's script (opr150.script's opening comment
// has its statements).
func oracleScript(t *testing.T, path string) []oracleCase {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	var cases []oracleCase

	for line := range strings.SplitSeq(string(data), "\n") {
		op, rest, _ := strings.Cut(strings.TrimSpace(line), " ")

		switch op {
		case "CASE":
			id, _, _ := strings.Cut(rest, " ")
			cases = append(cases, oracleCase{id: id})
		case "SEND", "SENDF", "WAIT", "WAITRE":
			quoted, err := strconv.QuotedPrefix(rest)
			if err != nil {
				t.Fatalf("%s: %q: %v", path, line, err)
			}

			text, err := strconv.Unquote(quoted)
			if err != nil {
				t.Fatalf("%s: %q: %v", path, line, err)
			}

			c := &cases[len(cases)-1]
			c.steps = append(c.steps, oracleStep{op: op, text: text})
		case "WAITOR":
			// WAITOR "text" secs "keys": the keys are typed if the text
			// hasn't come in secs.
			c := &cases[len(cases)-1]
			c.steps = append(c.steps, oracleWaitOr(t, path, line, rest))
		case "SLEEP":
			secs, err := strconv.ParseFloat(rest, 64)
			if err != nil {
				t.Fatalf("%s: %q: %v", path, line, err)
			}

			// The step's time is in milliseconds (a SLEEP may be 0.5).
			c := &cases[len(cases)-1]
			c.steps = append(c.steps, oracleStep{op: op, ms: int(secs * 1000)})
		}
	}

	return cases
}

// oracleWaitOr is a WAITOR statement's step, from the rest of its line:
// a quoted text, seconds, and quoted keys.
func oracleWaitOr(t *testing.T, path, line, rest string) oracleStep {
	t.Helper()

	unquote := func(rest string) (string, string) {
		quoted, err := strconv.QuotedPrefix(rest)
		if err != nil {
			t.Fatalf("%s: %q: %v", path, line, err)
		}

		text, err := strconv.Unquote(quoted)
		if err != nil {
			t.Fatalf("%s: %q: %v", path, line, err)
		}

		return text, strings.TrimSpace(rest[len(quoted):])
	}

	text, rest := unquote(rest)
	_, rest, _ = strings.Cut(rest, " ")
	keys, _ := unquote(strings.TrimSpace(rest))

	return oracleStep{op: "WAITOR", text: text, keys: keys}
}

// oracleLog reads a probe's log: each case's pieces, one for each SEND,
// in order. A case run more than once is its last run's.
func oracleLog(t *testing.T, path string) map[string][]string {
	t.Helper()

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	cases := map[string][]string{}

	var id string

	for _, part := range bytes.Split(raw, []byte("\n#### "))[1:] {
		marker, data, _ := bytes.Cut(part, []byte("\n"))

		switch {
		case bytes.HasPrefix(marker, []byte("CASE ")):
			id = strings.Fields(string(marker))[1]
			cases[id] = nil
		case bytes.HasPrefix(marker, []byte("SEND ")) && id != "":
			cases[id] = append(cases[id], string(data))
		case bytes.HasPrefix(marker, []byte("END")):
			id = ""
		}
	}

	return cases
}

// oracleReplay types cases at l, the console, as the probe's driver did,
// and gives each case's pieces, one for each SEND. Run runs them.
type oracleReplay struct {
	s *multitest.System
	l *multitest.Line

	// marks are where in l's output each SEND's piece starts, after
	// start, the output before the first; at is when each was typed.
	marks []int
	at    []time.Time

	// ids is each SEND's case.
	ids []string

	// group is the last WAITRE's first group, for SENDF's "{1}".
	group string

	// waits and sleep are the WAITs and SLEEPs since the last SEND, a
	// case's last ones the next case's first SEND's.
	waits []oracleStep
	sleep time.Duration

	// busyKeys lets an interrupt key that a WAIT comes before (Ctrl/C
	// after "LSPIN STARTED") be typed while a program computes, when
	// the machine is never idle: the mu151 replay's.
	busyKeys bool

	// armed holds a SEND's keys until the console's terminal has a read
	// posted too, so that none goes as type-ahead while a command's
	// output drains with the machine idle: the run174 replay's, under a
	// loaded host.
	armed bool
}

// newOracleReplay starts a replay at l, after what l has written so far.
func newOracleReplay(s *multitest.System, l *multitest.Line) *oracleReplay {
	return &oracleReplay{s: s, l: l, marks: []int{len(l.RawOutput())}, at: []time.Time{time.Now()}}
}

// idle reports whether no process is current or computable.
func (r *oracleReplay) idle() bool {
	sched := r.s.C.RTL.Scheduler()
	_, current := sched.Current()

	return !current && len(sched.Computable()) == 0
}

// pending reports whether a SLEEP has something to wait for: a wait on
// the host, which takes the host's time (DCL's WAIT is one, and a SPAWN's
// new process's start). A timer is not: when every process waits, the
// system loop moves the clock on to the next timer at once, so an image
// that hibernates five seconds (SPIN) is seen hibernating only while the
// machine is idle, before the clock moves.
func (r *oracleReplay) pending() bool {
	return r.s.C.RTL.System.HostWaitPending() || r.s.C.HostJobsRunning()
}

// add adds c's SENDs to l's script.
func (r *oracleReplay) add(c oracleCase) { r.addSome(c, -1) }

// addSome adds c's first n SENDs to l's script, or all of them if n is
// negative. A WAITOR is a SEND of its keys, then a WAIT: the replay's
// keys go only when the machine is idle, waiting for them, and the
// probe's every WAITOR timed out and typed its keys.
func (r *oracleReplay) addSome(c oracleCase, n int) {
	for _, step := range c.steps {
		if n == 0 {
			break
		}

		switch step.op {
		case "WAIT", "WAITRE":
			r.waits = append(r.waits, step)
		case "SLEEP":
			r.sleep += time.Duration(step.ms) * time.Millisecond
		case "SEND", "SENDF", "WAITOR":
			r.ids = append(r.ids, c.id)

			send := step
			if step.op == "WAITOR" {
				send = oracleStep{op: "SEND", text: step.keys}
			}

			r.l.KeysWhen(r.due(len(r.ids)-1, r.waits, r.sleep, r.busy(send)), r.keys(send))
			r.waits, r.sleep = nil, 0
			n--

			if step.op == "WAITOR" {
				r.waits = append(r.waits, oracleStep{op: "WAIT", text: step.text})
			}
		}
	}
}

// addKeys types keys that aren't the script's, a run's own (an id ""
// that no comparison asks for), once the machine is idle and the waits'
// texts have come: what the author typed by hand after a stop. The
// WAITs the stop left, whose texts never came, go.
func (r *oracleReplay) addKeys(keys string, waits ...string) {
	r.waits, r.sleep = nil, 0

	for _, w := range waits {
		r.waits = append(r.waits, oracleStep{op: "WAIT", text: w})
	}

	r.ids = append(r.ids, "")
	r.l.KeysWhen(r.due(len(r.ids)-1, r.waits, r.sleep, false), r.keys(oracleStep{op: "SEND", text: keys}))
	r.waits, r.sleep = nil, 0
}

// busy reports whether send may go while a program computes
// (busyKeys): one interrupt key, after a WAIT.
func (r *oracleReplay) busy(send oracleStep) bool {
	return r.busyKeys && len(r.waits) > 0 && len(send.text) == 1 && strings.ContainsAny(send.text, "\x03\x0f\x19")
}

// due is when SEND k may be typed: the machine idle (unless busy), the WAITs' texts
// written since SEND k-1, one after the other, and its SLEEPs passed, or
// nothing pending. The driver's WAIT looked from the last WAIT's match,
// so a text left over from before could let keys go while a command still
// ran (C04's LOGOUT); the replay's keys never go before the machine is
// idle, so each WAIT looks at what is new.
func (r *oracleReplay) due(k int, waits []oracleStep, sleep time.Duration, busy bool) func() bool {
	return func() bool {
		if !busy && !r.idle() {
			return false
		}

		if r.armed && !busy && !r.l.Terminal().ReadArmed() {
			return false
		}

		out := r.l.RawOutput()
		seen, group := r.marks[k], r.group

		for _, w := range waits {
			if w.op == "WAITRE" {
				m := regexp.MustCompile(w.text).FindStringSubmatchIndex(out[seen:])
				if m == nil {
					return false
				}

				if len(m) >= 4 {
					group = out[seen+m[2] : seen+m[3]]
				}

				seen += m[1]

				continue
			}

			i := strings.Index(out[seen:], w.text)
			if i < 0 {
				return false
			}

			seen += i + len(w.text)
		}

		if time.Since(r.at[k]) < sleep && r.pending() {
			return false
		}

		r.group = group
		r.marks = append(r.marks, len(out))
		r.at = append(r.at, time.Now())

		return true
	}
}

// keys are step's keys, a SENDF's "{1}" the last WAITRE's group.
func (r *oracleReplay) keys(step oracleStep) func() string {
	return func() string {
		if step.op == "SENDF" {
			return strings.ReplaceAll(step.text, "{1}", r.group)
		}

		return step.text
	}
}

// pieces are each case's pieces, once the replay has run.
func (r *oracleReplay) pieces() map[string][]string {
	out := r.l.RawOutput()
	got := map[string][]string{}

	for k, id := range r.ids {
		end := len(out)
		if k+2 < len(r.marks) {
			end = r.marks[k+2]
		}

		if k+1 < len(r.marks) {
			got[id] = append(got[id], out[r.marks[k+1]:end])
		}
	}

	return got
}

// oracleMask is a regular expression and what its matches become, or a
// function that rewrites a piece.
type oracleMask struct {
	re   *regexp.Regexp
	with string
	fn   func(string) string
}

// apply is the piece masked.
func (m oracleMask) apply(piece string) string {
	if m.fn != nil {
		return m.fn(piece)
	}

	return m.re.ReplaceAllString(piece, m.with)
}

// oracleMasks bring a piece of either side to one convention (this
// file's opening comment).
var oracleMasks = []oracleMask{
	{re: regexp.MustCompile(`[\x00\r]`), with: ""},
	{re: regexp.MustCompile(`SIMVAX`), with: "GOVAX"},
	// Ctrl/T's counts, then dates and times of day.
	{re: regexp.MustCompile(`CPU=\S+ PF=\d+ IO=\d+ MEM=\d+`), with: "CPU=c PF=p IO=i MEM=m"},
	// A one-digit day's padding blank (" 9-DEC-2026") goes first, as
	// testproc.UnpadDay takes it out, so that a date lines up the same
	// on the first nine days of a month as on the others.
	{re: regexp.MustCompile(`(?m)(^| ) (\d-[A-Z]{3}-\d{4})`), with: "${1}${2}"},
	{re: regexp.MustCompile(`\d{1,2}-[A-Z]{3}-\d{4} \d\d:\d\d:\d\d\.\d\d`), with: "dd-mmm-yyyy hh:mm:ss.cc"},
	{re: regexp.MustCompile(`\d\d:\d\d:\d\d(\.\d\d)?`), with: "hh:mm:ss"},
	// A date before a time without hundredths (LIBRARY/LIST's "on
	// 8-DEC-2026 22:01:03"), the spaces before it one, so that a run on
	// another day than the probe's, or a day of two digits, compares.
	{re: regexp.MustCompile(` +\d{1,2}-[A-Z]{3}-\d{4}( +hh:mm:ss)`), with: " dd-mmm-yyyy$1"},
	// F$FAO's !XL of $STATUS: VMS 7.1's printed 7FFEC964 after every
	// command (the phase doc's A.11).
	{re: regexp.MustCompile(`STATUS %X[0-9A-F]{8}`), with: "STATUS %Xssssssss"},
	// The speed of the simh VAX's console, 300; govax's is 9600.
	{re: regexp.MustCompile(`(Speed|Input|Output):( *) 300 `), with: "$1:${2}9600 "},
	// A batch job's accounting, whose counts are the run's (VMS 7.1
	// wrapped a long elapsed time onto a line of its own).
	{re: regexp.MustCompile(`(?m)^  Accounting information:\n(?:  .*\n)*?  Charged CPU time:.*(?:\n[0-9.]+$)?`), with: "  Accounting information: ..."},
	// The operator log's version.
	{re: regexp.MustCompile(`OPERATOR\.LOG;\d+`), with: "OPERATOR.LOG;v"},
}

// oracleCanon is a piece brought to the comparison's convention.
func oracleCanon(piece string) string { return oracleRules{}.canon(piece) }

// canon is a piece brought to the convention by the rules' masks: pre's
// once NULs and carriage returns are gone (oracleMasks' first), then
// oracleMasks, then masks.
func (rules oracleRules) canon(piece string) string {
	masks := slices.Concat(oracleMasks[:1], rules.pre, oracleMasks[1:], rules.masks)

	for _, m := range masks {
		piece = m.apply(piece)
	}

	return piece
}

// oracleDifferences are the pieces govax sends otherwise than VMS 7.1
// did, by case and SEND ("B12#1", from 1), and why. Those that are
// govax's own are DEVIATIONS.md's (its Phase 150 entry); the rest are the
// run's.
var oracleDifferences = map[string]string{
	// The run's.
	"B12#1": "SYS$BATCH was stopped on the VAX, so the job was pending (the README); the replay's is started",
	"B12#2": "the probe stopped at B12's SYNCHRONIZE, the queue stopped, and went on by hand (oracleBatchLog holds the job's log)",
	"O08#4": "the job had gone three seconds after it ended (NOSUCHENT); govax keeps a job's end for the next SYNCHRONIZE (corevms's jobEnd)",
	"O09#3": "as O08#4, and REQUEST's status after /ABORT, which the job ended with, has no message in govax",
	"O12#1": "the replay's system has no system volume for SYS$MANAGER:OPERATOR.LOG (TestOperatorLog holds REPLY/LOG's messages)",
	"T03#1": "the replay's system has no DUA0 (NOSUCHDEV); a disk that exists is IVDEVNAM, as on the VAX (TestShowTerminal)",
	"T04#1": "the simh console's permanent characteristics are an LA36's, 132 columns; govax's console's are its driven VT100's",
	"C04#6": "the driver typed LOGOUT while S still ran (its WAIT took the SUB> prompt left from before), so VMS echoed it after S's prompt",
	"C04#7": "as C04#6",

	// govax's.
	"B08#1": "VMS's SET TERMINAL sends ESC > (the keypad's numeric mode); govax's sends nothing",
	"B08#4": "as B08#1",
	"C06#1": "as B08#1",
	"C06#3": "as B08#1",
	"O10#1": "VMS writes a line as LF, text, CR, so the OPRNOTIF line's LF comes with Ctrl/C's echo; govax ends the line with CR LF, and the echo starts a new row: a blank row between",
	"O10#2": "REQUEST's Ctrl/C echoes Interrupt, VMS's Cancel; and O10#1's blank row",
	"G01#3": "(tt143) a subprocess's WRITE held while the parent's line is typed goes out after the parent's own output; VMS's, queued in the driver, went first",
}

// oracleStopped are the cases the probe's run stopped in, whose pieces
// stop there: only those VMS's log has are compared.
var oracleStopped = map[string]bool{"B12": true}

// oracleRules are a probe's own part of the comparison: its masks (pre's
// before oracleMasks, masks' after them); the pieces that differ, and
// why; the pieces that differ or not as the replay's timing falls
// (timing), not compared, and why; the cases its run stopped in; and moveLF, the pieces ("D02#2")
// whose next piece of VMS's gives them the line feed it starts with.
//
// VMS writes a record as a line feed, the text, and a carriage return:
// a key typed while a program runs, after the record "LSPIN STARTED",
// comes before the next record's line feed. govax ends each line with
// CR LF, so its line feed comes before the key. moveLF names the pieces
// that end where such a key was typed.
type oracleRules struct {
	pre, masks  []oracleMask
	differences map[string]string
	timing      map[string]string
	stopped     map[string]bool
	moveLF      map[string]bool
}

// oracleCompare holds got's pieces to want's, case by case for ids.
func oracleCompare(t *testing.T, ids []string, want, got map[string][]string) {
	t.Helper()

	oracleCompareWith(t, oracleRules{differences: oracleDifferences, stopped: oracleStopped}, ids, want, got)
}

// oracleCompareWith is oracleCompare by a probe's rules.
func oracleCompareWith(t *testing.T, rules oracleRules, ids []string, want, got map[string][]string) {
	t.Helper()

	canon := func(pieces []string) []string {
		out := make([]string, len(pieces))
		for i, p := range pieces {
			out[i] = rules.canon(p)
		}

		return out
	}

	for _, id := range ids {
		w, g := canon(want[id]), canon(got[id])
		if len(g) != len(w) && !rules.stopped[id] {
			t.Errorf("%s: govax's run has %d pieces, VMS's %d", id, len(g), len(w))
		}

		for i := 1; i < len(w); i++ {
			if rules.moveLF[fmt.Sprintf("%s#%d", id, i)] && strings.HasPrefix(w[i], "\n") {
				w[i-1], w[i] = w[i-1]+"\n", w[i][1:]
			}
		}

		for i := range min(len(w), len(g)) {
			key := fmt.Sprintf("%s#%d", id, i+1)
			wc, gc := w[i], g[i]

			if _, timed := rules.timing[key]; timed {
				continue
			}

			if why, known := rules.differences[key]; known {
				if wc == gc {
					t.Errorf("%s is listed as a difference (%s), but govax's is VMS's now", key, why)
				}

				continue
			}

			if wc != gc {
				t.Errorf("%s:\nVMS 7.1:\n%q\ngovax:\n%q", key, wc, gc)
			}
		}
	}
}

// TestOpr150Oracle replays the opr150 probe and tt143's cases E01, G01,
// G02, and H02 (this file's opening comment).
func TestOpr150Oracle(t *testing.T) {
	testproc.Parallel(t)

	t.Run("opr150", func(t *testing.T) {
		if testproc.Isolate(t) {
			return
		}

		oracleOpr150(t)
	})

	t.Run("tt143", func(t *testing.T) {
		if testproc.Isolate(t) {
			return
		}

		oracleTT143(t)
	})
}

// oracleConsole boots a system with SYS$BATCH started, logs SYSTEM in at
// the console, and types setup there, as the probe's set-up procedure
// did: the files' lines are written to SYSTEM's directory first.
func oracleConsole(t *testing.T, files map[string]string, setup ...string) (*multitest.System, *multitest.Line) {
	t.Helper()

	// 63 units make the interactive limit VMS 7.1's 64.
	s := multitest.New(t, multitest.Options{System: true, Homes: true, Limit: 63, Budget: 3 * time.Minute})

	// SYSTEM's home is DUA1:[SYSTEM], on the scratch volume, as SYS$LOGIN
	// was on the VAX, where the procedure built its files and the batch
	// jobs wrote their logs.
	s.Dispatch("CREATE/DIRECTORY DUA1:[SYSTEM]")

	if err := s.C.RTL.System.UpdateAuthorization(func(f *uaf.File) error {
		if r, ok := f.Find("SYSTEM"); ok {
			r.Device, r.Directory = "DUA1:", "[SYSTEM]"
		}

		return nil
	}); err != nil {
		t.Fatal(err)
	}

	queues := filepath.Join(t.TempDir(), "qman.json")
	s.C.QueueFile = queues
	s.C.RTL.System.SetQueueFile(queues)

	for _, cmd := range []string{"START/QUEUE/MANAGER", "INITIALIZE/QUEUE/BATCH/START SYS$BATCH"} {
		if out := s.Dispatch(cmd); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Fatalf("%s: %s", cmd, out)
		}
	}

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	for name, from := range files {
		data, err := os.ReadFile(from)
		if err != nil {
			t.Fatal(err)
		}

		s.WriteFile("DUA1:[SYSTEM]"+name, strings.Split(strings.TrimRight(string(data), "\n"), "\n")...)
	}

	op.Type(append([]string{"SET DEFAULT SYS$LOGIN"}, setup...)...)

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	return s, op
}

// oracleOpr150 is the opr150 probe's replay.
func oracleOpr150(t *testing.T) {
	files := map[string]string{"SPIN.MAR": "spin.mar"}
	for _, name := range []string{"REPLIER", "REQUESTER", "OPR150R", "OPR150BB", "OPR150OK", "OPR150ER"} {
		files[name+".COM"] = strings.ToLower(name) + ".com"
	}

	for name, file := range files {
		files[name] = filepath.Join(oracleProbe, file)
	}

	s, op := oracleConsole(t, files,
		"SET TERMINAL/DEVICE_TYPE=VT100/LINE_EDITING/OVERSTRIKE/WIDTH=80/PAGE=24/WRAP/ECHO/TYPE_AHEAD/LOWERCASE/TAB/TTSYNC/NOESCAPE/NOPASTHRU/BROADCAST",
		"SET BROADCAST=ALL", "SET CONTROL=Y", "SET NOCONTROL=T", `SET PROMPT="$ "`,
		"SET PROCESS/PRIVILEGE=(OPER,SECURITY,CMKRNL,SYSNAM)",
		"W :== WRITE SYS$OUTPUT",
		"MACRO/OBJECT=SPIN.OBJ SPIN.MAR",
		"LINK/EXECUTABLE=S.EXE SPIN",
		"LINK/EXECUTABLE=SPINNINGFORAVERYLONGTIME.EXE SPIN")

	cases := oracleScript(t, filepath.Join(oracleProbe, "opr150.script"))
	r := newOracleReplay(s, op)

	var ids []string

	for _, c := range cases {
		r.add(c)
		ids = append(ids, c.id)
	}

	start := time.Now()

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	t.Logf("the replay took %s", time.Since(start))

	// OPR150_LOG, set, names a file for govax's bytes, to look at.
	if out := os.Getenv("OPR150_LOG"); out != "" {
		_ = os.WriteFile(out, []byte(op.RawOutput()), 0o600)
	}

	log := filepath.Join(oracleProbe, "vax", "opr150.raw")
	got := r.pieces()

	oracleCompare(t, ids, oracleLog(t, log), got)
	oracleBatchLog(t, log, got["B12"])
}

// oracleBatchLog holds B12's job log, which the replay TYPEs as the
// script's B12 does, to the one the author TYPEd by hand after the
// probe's run (its README), from its first command to the job's end.
func oracleBatchLog(t *testing.T, log string, b12 []string) {
	t.Helper()

	raw, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}

	jobLog := func(text string) string {
		text = oracleCanon(text)

		i := strings.Index(text, "$ SET NOON\n")
		j := strings.Index(text, "  Accounting information: ...")

		if i < 0 || j < i {
			return ""
		}

		return text[i:j]
	}

	_, byHand, _ := bytes.Cut(raw, []byte("type sys$login:opr150bb.log"))
	want := jobLog(string(byHand))

	if len(b12) < 3 || want == "" {
		t.Fatalf("B12's job log: %d pieces, VMS's log found %v", len(b12), want != "")
	}

	if got := jobLog(b12[2]); got != want {
		t.Errorf("B12's job log:\nVMS 7.1:\n%q\ngovax:\n%q", want, got)
	}
}

// oracleTT143 is the replay of tt143's E01, G01, G02, and H02.
func oracleTT143(t *testing.T) {
	probe := filepath.Join("..", "..", "testdata", "tt143")

	s, op := oracleConsole(t, map[string]string{"WRITER.COM": filepath.Join(probe, "writer.com")},
		"SET TERMINAL/DEVICE_TYPE=VT100/LINE_EDITING/OVERSTRIKE/WIDTH=80/PAGE=24/WRAP/ECHO/TYPE_AHEAD/LOWERCASE/TAB/TTSYNC/NOESCAPE/NOPASTHRU",
		"SET CONTROL=Y", "SET NOCONTROL=T", `SET PROMPT="$ "`,
		"W :== WRITE SYS$OUTPUT")

	ids := []string{"E01", "G01", "G02", "H02"}
	r := newOracleReplay(s, op)

	for _, c := range oracleScript(t, filepath.Join(probe, "tt143.script")) {
		for _, id := range ids {
			if c.id == id {
				r.add(c)
			}
		}
	}

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	oracleCompare(t, ids, oracleLog(t, filepath.Join(probe, "vax", "tt143.raw")), r.pieces())
}
