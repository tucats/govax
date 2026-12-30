package multitest_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/uaf"
)

// The Phase 174 oracle (docs/planning/PHASE-174 - RUN process.md,
// subtask 8): the run174 probe's script typed at a multiuser govax's
// console as the probe's driver typed it at VMS 7.1's, and what govax
// sends the terminal compared with what VMS sent, one SEND at a time, as
// the Phase 150 oracle does (opr150oracle_test.go's opening comment).
//
// The cases make detached processes and RUN subprocesses with RUN's
// qualifiers (DETINFO reports what each has), LOGINOUT processes with
// and without /AUTHORIZE, processes that a timer calls again and again
// (TICK), CANCEL, and, in a batch job as TESTER, a creator without
// privileges. The replay's system is set up as the VAX was: RUN174.COM,
// run from DUA1:[SYSTEM], builds DUA1:[RUN174] and DETINFO and TICK
// there.
//
// The scheduling cases' times are a fifth of the probe's (run174Times):
// the intervals and delays RUN is given, the batch job's WAITs, and the
// SLEEPs the driver waited for a process's calls. Such a SLEEP is a DCL
// WAIT the replay types at the console (run174Add), its piece compared
// with nothing: the system loop's clock counts instructions, and when
// every process waits it jumps to the next timer, so a SLEEP waited out
// at an idle prompt would take the clock through every timer to come
// (HOLD's half hour among them); during a WAIT, a wait for the host's
// time, the clock follows the host's. The other cases' SLEEPs, which
// waited for a process to end, are the replay's usual ones, cut short
// when no process waits for the host; its keys wait for the machine to
// be idle and the console's terminal to read (oracleReplay.armed).

// run174Probe is the run174 probe's directory, from this package's.
var run174Probe = filepath.Join("..", "..", "testdata", "run174")

// run174Scaled are the cases whose SLEEPs wait for a timer's calls, and
// are kept, a fifth as long.
var run174Scaled = map[string]bool{
	"H01": true, "H02": true, "H03": true, "H04": true, "H05": true, "H06": true,
	"H08": true, "T02": true, "Z99": true,
}

// run174Times are the times the probe types (and the batch job's
// procedure holds) and the replay's, a fifth as long, which the replay
// types instead and the masks give back.
var run174Times = []struct{ vms, govax string }{
	{"/DELAY=0:00:05", "/DELAY=0:00:01"},
	{"/INTERVAL=0:00:03", "/INTERVAL=0:00:00.60"},
	{"/DELAY=0:00:04", "/DELAY=0:00:00.80"},
	{"/SCHEDULE=+0:00:06", "/SCHEDULE=+0:00:01.20"},
	{"/INTERVAL=0:00:05", "/INTERVAL=0:00:01"},
	{"WAIT 0:00:08", "WAIT 0:00:01.60"},
	{"WAIT 0:00:12", "WAIT 0:00:02.40"},
}

// run174Scale is text with the probe's times the replay's.
func run174Scale(text string) string {
	for _, tm := range run174Times {
		text = strings.ReplaceAll(text, tm.vms, tm.govax)
	}

	return text
}

// run174Pre gives back the probe's times, before oracleMasks.
var run174Pre = []oracleMask{
	{fn: func(piece string) string {
		for _, tm := range run174Times {
			piece = strings.ReplaceAll(piece, tm.govax, tm.vms)
		}

		return piece
	}},
}

// run174Masks are the probe's own masks, after oracleMasks: what can't
// be the same on two systems.
var run174Masks = []oracleMask{
	// The node: govax's SHOW PROCESS and SHOW SYSTEM name its node
	// (GOVAX in a test, vax.node.name or the host's short name in a
	// run), and SHOW SYSTEM the system as govax.
	{re: regexp.MustCompile(`Node: \S+ +Process name`), with: "Node: GOVAX  Process name"},
	{re: regexp.MustCompile(`(?m)^.*  on node \S+ +`), with: "OpenVMS V7.1  on node GOVAX  "},
	// PIDs, but not a hexadecimal status (%X...) or mask.
	{re: regexp.MustCompile(`(^|[^%X0-9A-Za-z])[0-9A-F]{8}\b`), with: "${1}pppppppp"},
	// The batch job's entry number.
	{re: regexp.MustCompile(`entry \d+\)`), with: "entry n)"},
	{re: regexp.MustCompile(`\$ENTRY == "\d+"`), with: `$ENTRY == "n"`},
}

// run174Differences are the pieces govax sends otherwise than VMS 7.1
// did, by case and SEND, and why: the run's, and govax's own
// (DEVIATIONS.md's Phase 174 entry).
var run174Differences = map[string]string{}

// run174Timing are the pieces that differ or not as the replay's timing
// falls, not compared, and why.
var run174Timing = map[string]string{}

// run174Differ adds keys, separated by spaces, to differences, each
// with why.
func run174Differ(m map[string]string, why string, keys string) {
	for k := range strings.FieldsSeq(keys) {
		m[k] = why
	}
}

// TestRUN174Oracle replays the run174 probe (this file's opening
// comment).
func TestRUN174Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	want := oracleLog(t, filepath.Join(run174Probe, "vax", "run174.raw"))
	s, op := run174Console(t)

	r := newOracleReplay(s, op)
	r.armed = true

	var ids []string

	for _, c := range oracleScript(t, filepath.Join(run174Probe, "run174.script")) {
		// govax has no SYSGEN: S00's MCR SYSGEN is ACTIMAGE, and its
		// prompt never comes.
		c.steps = slices.DeleteFunc(c.steps, func(step oracleStep) bool {
			return step.op == "WAIT" && step.text == "SYSGEN> "
		})

		for i := range c.steps {
			step := &c.steps[i]
			step.text = run174Scale(step.text)

			// A scheduling case's SLEEP becomes a WAIT (run174Add); any
			// other is the replay's usual one, which passes at once unless
			// a process waits for the host (a file being written).
			if step.op == "SLEEP" && run174Scaled[c.id] {
				step.ms /= 5
			}
		}

		ids = append(ids, c.id)
		run174Add(r, c)
	}

	start := time.Now()

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	t.Logf("the replay took %s", time.Since(start))

	got := r.pieces()

	// RUN174_LOG, set, names a file for govax's bytes; RUN174_DIFFS one
	// for each piece that differs, both sides, to look at.
	if out := os.Getenv("RUN174_LOG"); out != "" {
		_ = os.WriteFile(out, []byte(op.RawOutput()), 0o600)
	}

	rules := oracleRules{pre: run174Pre, masks: run174Masks, differences: run174Differences, timing: run174Timing}

	if out := os.Getenv("RUN174_DIFFS"); out != "" {
		msg157WriteDiffs(out, rules, ids, want, got)
	}

	oracleCompareWith(t, rules, ids, want, got)
}

// run174Add adds c's SENDs to r, each SLEEP left in it a DCL WAIT as
// long typed at the console once the WAITs before it have seen their
// text (this file's opening comment), its piece one of no case's.
func run174Add(r *oracleReplay, c oracleCase) {
	part := oracleCase{id: c.id}

	for _, step := range c.steps {
		if step.op != "SLEEP" || !run174Scaled[c.id] {
			part.steps = append(part.steps, step)

			continue
		}

		// The part's last WAITs stay for the WAIT command's keys.
		r.add(part)
		part.steps = nil

		wait := oracleStep{op: "SEND", text: fmt.Sprintf("WAIT 0:00:%05.2f\r", float64(step.ms)/1000)}

		r.ids = append(r.ids, "")
		r.l.KeysWhen(r.due(len(r.ids)-1, r.waits, 0, false), r.keys(wait))

		// The next keys wait for the prompt after it, as DCL writes it:
		// the machine is idle during the WAIT, and keys typed then would
		// be type-ahead.
		r.waits, r.sleep = []oracleStep{{op: "WAIT", text: "\x00$ "}}, 0
	}

	r.add(part)
}

// run174Console boots a system as the probe's VAX was: SYS$BATCH
// started, TESTER ([200,201]) an account, SYSTEM's home DUA1:[SYSTEM]
// on the scratch volume, the probe's files there, SYSTEM logged in at
// the console, and RUN174.COM run, which leaves the console in
// RUN174_DIR.
func run174Console(t *testing.T) (*multitest.System, *multitest.Line) {
	t.Helper()

	tester := corevms.UserAccount{Name: "TESTER", UIC: 0o200<<16 | 0o201}

	// 63 units make the interactive limit VMS 7.1's 64.
	s := multitest.New(t, multitest.Options{
		System: true, Homes: true, Limit: 63, Budget: 5 * time.Minute,
		Accounts: []corevms.UserAccount{tester},
	})

	// The VAX's node, which oracleMasks makes GOVAX on both sides.
	s.C.RTL.System.NodeName = "SIMVAX"

	s.Dispatch("CREATE/DIRECTORY DUA1:[SYSTEM]")

	if err := s.C.RTL.System.UpdateAuthorization(func(f *uaf.File) error {
		if r, ok := f.Find("SYSTEM"); ok {
			r.Device, r.Directory = "DUA1:", "[SYSTEM]"
		}

		// The VAX's TESTER was authorized the TMPMBX and NETMBX it has
		// by default (T00's AUTHORIZE SHOW).
		if r, ok := f.Find("TESTER"); ok {
			r.Privileges = r.DefaultPrivileges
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

	for _, name := range []string{
		"RUN174.COM", "DETINFO.MAR", "TICK.MAR", "LOGIN174.COM", "RUN174T.COM",
		"FINDPID.COM", "STOPNAME.COM", "R08.COM",
	} {
		data, err := os.ReadFile(filepath.Join(run174Probe, strings.ToLower(name)))
		if err != nil {
			t.Fatal(err)
		}

		text := run174Scale(strings.TrimRight(string(data), "\n"))
		s.WriteFile("DUA1:[SYSTEM]"+name, strings.Split(text, "\n")...)
	}

	op.Type("SET DEFAULT SYS$LOGIN", "@RUN174", "WRITE SYS$OUTPUT \"RUN174 IS SET UP\"")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	// RUN174.COM's DELETE of the files an earlier run left finds none.
	if got := op.Transcript(); !strings.Contains(got, "RUN174 IS SET UP") || !strings.Contains(got, "TICK.EXE;1") ||
		strings.Contains(got, "-F-") {
		t.Fatalf("the setup:\n%s", got)
	}

	return s, op
}

// The pieces that differ, by why (run174Differences, run174Timing).
func init() {
	d, timing := run174Differences, run174Timing

	// The run's: the VAX's system and accounts.
	run174Differ(d, "the run's: govax's F$GETSYI(\"VERSION\") is V7.3, its nominal VMS",
		"S00#3")
	run174Differ(d, "the run's: VMS's SYSTEM held NET$MANAGE and its node's SYS$NODE_ identifier (govax has no system rights)",
		"S00#7")
	run174Differ(d, "the run's: the VAX's SYSTEM account's BYTLM (32768), its session's Ctrl/T (an AST), its page fault cluster, and the paging file quota that VMS's SHOW, an image, had used",
		"S00#9")
	run174Differ(d, "govax's: there is no SYSGEN, so MCR SYSGEN is ACTIMAGE and SHOW/PQL and EXIT are DCL's",
		"S00#13 S00#14 S00#15")
	run174Differ(d, "the run's: SHOW SYSTEM lists the VAX's system processes, and each process's counts",
		"R09#11 Z99#8")
	run174Differ(d, "the run's: AUTHORIZE SHOW of the VAX's TESTER: its group's identifier PROT93, its home and LGICMD, its password and login history, its queue priority",
		"T00#3")
	run174Differ(d, "the run's: VMS's audit server reported the UAF's change to the console, an operator terminal for security; govax audits no UAF change",
		"T00#5 T00#18")
	run174Differ(d, "the run's: the VAX's rights database names group 200 PROT93 ([PROT93,TESTER])",
		"T02#5")
	run174Differ(d, "the replay's: the driver typed MK while SYNCHRONIZE waited, so VMS echoed it after the prompt, in the next piece; the replay's keys wait for the prompt (oracleReplay.armed)",
		"T00#14 T00#15")

	// govax's own (DEVIATIONS.md's Phase 174 entry), and the run's
	// homes. Each DETINFO report: JPI$_PRI, which VMS's I/O boost had
	// raised a step while DETINFO ran. JPI$_BYTLM is VMS's, the quota
	// less 384 (LOGINOUT's less 512), since Phase 212 charged a job's
	// open files and its DCL; a job with a RUN subprocess showed 64
	// bytes fewer on VMS, for a reason that isn't known (DEVIATIONS.md's
	// Phase 212 entry).
	run174Differ(d, "JPI$_PRI (VMS's boosted a step by its I/O)",
		"R01#4 R02#4 R05#11 P01#10 P01#12 P01#14 P02#7 P02#9 P03#7 P03#9 P04#10 P04#12 P04#14 P05#7 Q01#4")
	run174Differ(d, "a subprocess's report: JPI$_PRI, the job's BYTLM (the VAX's SYSTEM's 32768, and 64 bytes that a RUN subprocess took on VMS), and SYS$LOGIN, the replay's SYSTEM's home (DUA1:[SYSTEM]) where the VAX's was SYS$SYSROOT:[SYSMGR]",
		"R03#4 R04#4 Q04#9 Q04#11")
	run174Differ(d, "JPI$_PRI, and the creator's BYTLM, the VAX's SYSTEM's 32768 (TQLM is VMS's, the 28 that the creator had left)",
		"Q02#8")
	run174Differ(d, "QLOW: at PQL_M's minimums VMS's process wrote no report, for a reason the probe doesn't show; govax's has room in FILLM 2 and BYTLM 1024 for its image and its report (Phase 212), and its report is there",
		"Q03#4 T01#5 T01#13")
	run174Differ(d, "/DUMP writes no DETINFO.DMP",
		"P07#15")
	run174Differ(d, "the directory: no DETINFO.DMP, QLOW's reports there, and the logs' sizes",
		"Z99#10")
	// R08.COM's SET MESSAGE: the messages agree, each with the fields
	// that the procedure left on (Phase 214). Only the pieces differ.
	run174Differ(d, "the replay's: the bytes agree; the driver typed MK before the procedure's last prompt came, so VMS's prompt is in the next piece (oracleReplay.armed)",
		"R10#1 R10#2")
	run174Differ(d, "LOGINOUT's log: SHOW PROCESS/QUOTAS's page fault cluster and paging file quota (VMS's SHOW, an image, had used some), and $STATUS after it, VMS's %X10000001",
		"L01#4 L04#4")
	run174Differ(d, "as L01#4, with SYSTEM's home and the job's BYTLM (R03#4), and the byte count, VMS's 320 under its limit",
		"L05#4")
	run174Differ(d, "the batch job's log: the system rights (S00#7), SHOW PROCESS/QUOTAS's page fault cluster and paging file quota (L01#4), and the procedure's lines before its SET VERIFY, which VMS's log doesn't have",
		"T01#1")
	// The working set agrees: a login raises an account's values to
	// PQL_M's minimums, as VMS 7.1's did TESTER's (Sysgen.LoginQuotas).
	run174Differ(d, "a report from TESTER's job: JPI$_PRI, and in the subprocess's the job's BYTLM (R03#4's 64 bytes)",
		"T01#3 T01#7")
	run174Differ(d, "T05's and T05N's LOGINOUT logs: PROT93 (T02#5), TESTER's home, SHOW PROCESS/QUOTAS's page fault cluster and paging file quota (L01#4)",
		"T01#9 T01#11")

	// The replay's timing: how many calls a timer has made when TYPE
	// looks. The calls themselves are dclshell's TestRun174Scheduling's.
	run174Differ(timing, "I02's calls by the time TYPE looked: the replay's commands take longer, against its intervals a fifth of VMS's",
		"H02#4 H02#9 H02#16")
	run174Differ(timing, "TSUB's and TOUT's calls by the time TYPE looked (as H02#4)",
		"T02#1 T02#3 T02#9")
}
