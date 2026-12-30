package multitest_test

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/uaf"
)

// TestQuo212Oracle holds govax to VMS 7.1's record of Phase 212's quota
// probe, testdata/quo212 (docs/planning/PHASE-212 - process quotas.md,
// subtask 10): every count that QU212 shows after each request, the
// number of requests that each quota had room for and the status of the
// next, and the counts of DCL's processes of each kind, as a procedure's
// F$GETJPI and SHOW PROCESS/QUOTAS showed them.
//
// govax's session is first made the VAX's (quo212Session). What still
// differs is listed with its reason (quo212Differences), and a case of
// the list that comes to match fails the test.
func TestQuo212Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	probe211{
		name:        "quo212",
		prepare:     quo212Session,
		skip:        []string{"S00", "Z99"}, // the system's name, the files' sizes, the time
		normalize:   quo212Normalize,
		atVMS:       quo212AtVMS,
		differences: quo212Differences,
	}.run(t)
}

// quo212Session makes govax's session the one that the probe ran in at
// the VAX, where the counts depend on it:
//
//   - SYSTEM's BYTLM there is 32768 (govax's account has 27392);
//   - its session has Ctrl/T enabled as well as Ctrl/Y, and DCL holds an
//     AST for each (corevms's quotastanding.go);
//   - the VAX's PFCDEFAULT is 64, which SHOW PROCESS/QUOTAS shows.
//
// The probe's batch job needs a queue file of its own, for the queue
// manager that the script's setup starts.
func quo212Session(t *testing.T, s *multitest.System) {
	t.Helper()

	queues := filepath.Join(t.TempDir(), "queues.json")
	s.C.QueueFile = queues
	s.C.RTL.System.SetQueueFile(queues)

	// The session's own job, and the account, for the batch job's login.
	s.C.RTL.Process.Job.Pooled.BYTLM = 32768

	if err := s.C.RTL.System.UpdateAuthorization(func(f *uaf.File) error {
		r, _ := f.Find("SYSTEM")
		r.Quotas.BYTLM = 32768

		return nil
	}); err != nil {
		t.Fatal(err)
	}

	s.C.RTL.Sysgen.PFCDefault = 64
	s.Dispatch("SET CONTROL=T")
}

// quo212Rules take out of a line what is each system's own: times,
// process identifications, the node, a job table's name, the paging
// file quota (VMS's SHOW, an image, had charged its own pages), and the
// accounting that ends a detached process's log.
var quo212Rules = []struct {
	re   *regexp.Regexp
	with string
}{
	{regexp.MustCompile(`\d{1,2}-[A-Z]{3}-\d{4} \d\d:\d\d:\d\d\.\d\d`), "<time>"},
	{regexp.MustCompile(`Process ID:   [0-9A-F]{8}`), "Process ID:   <pid>"},
	{regexp.MustCompile(`created process is [0-9A-F]{8}`), "created process is <pid>"},
	{regexp.MustCompile(`Node: \S+ +Process name:`), "Node: <node> Process name:"},
	{regexp.MustCompile(`LNM\$JOB_[0-9A-F]{8}`), "LNM$$JOB_<job>"},
	{regexp.MustCompile(`Paging file quota: +-?\d+`), "Paging file quota: <pages>"},
	{regexp.MustCompile(`^(  Buffered I/O count:|  Direct I/O count:|  Page faults:|  Charged CPU time:).*$`), "$1 <accounting>"},
}

// quo212Normalize is one command's output with what is each system's
// own taken out (quo212Rules).
//
// The batch job's log (D9) loses the commands that govax's job echoed:
// the VAX's login turns verification off for SYSTEM's jobs, and its log
// has only what the commands wrote. And VMS's SYNCHRONIZE there found
// the job already gone, "%JBC-E-NOSUCHENT", where govax's waited for it
// (DEVIATIONS.md's Phase 98 entry: a job that has ended).
func quo212Normalize(id string, lines []string) []string {
	out := make([]string, 0, len(lines))

	for _, line := range lines {
		if id == "D9" && (strings.HasPrefix(line, "$") || strings.HasPrefix(line, "\t") ||
			strings.Contains(line, "%JBC-E-NOSUCHENT")) {
			continue
		}

		for _, r := range quo212Rules {
			line = r.re.ReplaceAllString(line, r.with)
		}

		out = append(out, line)
	}

	return out
}

// What the VAX's session carried from the case RW into the DCL cases
// after it. RW's subprocess, QU212W, waits there for a buffered I/O
// request that never completes, and VMS can't delete a process in that
// wait: it was still there when D1 to D6 ran, in SYSTEM's job, and its
// charges are in every count of theirs. They are the same in each case:
// two open files and 2176 bytes of the job's byte limit, a subprocess,
// and one AST of the creator's (what holds that AST isn't known: DCL
// spawned the subprocess with /NOWAIT). govax's QU212W ends, since
// govax delivers the timer AST that the program set as its way out.
// quo212AtVMS takes the charges out of VMS's counts, so that what the
// cases ask about (DCL's own files and bytes, a procedure's, a
// subprocess's) is still compared.
const (
	quo212StuckFiles = 2
	quo212StuckBytes = 2176
	quo212StuckASTs  = 1
	quo212StuckProcs = 1
)

// quo212Counts are the count lines of the DCL cases: a procedure's
// F$GETJPI lines, and SHOW PROCESS/QUOTAS's.
var (
	quo212AST       = regexp.MustCompile(`^AST (\d+)/50 `)
	quo212BYT       = regexp.MustCompile(`^BYT (\d+)/(\d+) FIL (\d+)/300$`)
	quo212PRC       = regexp.MustCompile(` PRC (\d+)/10$`)
	quo212ShowBYT   = regexp.MustCompile(`^( Buffered I/O byte count quota: +)(\d+)(  Buffered I/O limit: .*)$`)
	quo212ShowFIL   = regexp.MustCompile(`^( Timer queue entry quota: .*Open file quota: +)(\d+)$`)
	quo212ShowPRC   = regexp.MustCompile(`^( Paging file quota: .*Subprocess quota: +)(\d+)$`)
	quo212ShowAST   = regexp.MustCompile(`^( Default page fault cluster: .*AST quota: +)(\d+)$`)
	quo212Polluted  = map[string]bool{"D1": true, "D2": true, "D3": true, "D4": true, "D5": true, "D6": true}
	quo212Subproces = regexp.MustCompile(`^QU212J START INTERACTIVE \[.*\] (SYSTEM_1|QU212H)$`)
)

// quo212AtVMS takes QU212W's charges out of the counts of one command's
// output in VMS's record (the constants' comment). The AST is the
// creator's own, so the lines that a subprocess wrote keep theirs.
func quo212AtVMS(id string, lines []string) []string {
	if !quo212Polluted[id] {
		return lines
	}

	add := func(text string, n int) string {
		v, _ := strconv.Atoi(text)

		return strconv.Itoa(v + n)
	}

	// A subprocess's lines begin with its procedure's first line, which
	// names the process.
	subprocess := false

	for i, line := range lines {
		if quo212Subproces.MatchString(line) {
			subprocess = true
		}

		switch {
		case quo212AST.MatchString(line):
			if !subprocess {
				m := quo212AST.FindStringSubmatch(line)
				line = "AST " + add(m[1], quo212StuckASTs) + "/50 " + line[len(m[0]):]
			}
		case quo212BYT.MatchString(line):
			m := quo212BYT.FindStringSubmatch(line)
			line = fmt.Sprintf("BYT %s/%s FIL %s/300", add(m[1], quo212StuckBytes), add(m[2], quo212StuckBytes),
				add(m[3], quo212StuckFiles))
		case quo212PRC.MatchString(line):
			// The subprocess is its creator's: a subprocess's own count
			// of its subprocesses is 0 on both systems.
			if m := quo212PRC.FindStringSubmatch(line); m[1] != "0" {
				line = strings.TrimSuffix(line, m[0]) + " PRC " + add(m[1], -quo212StuckProcs) + "/10"
			}
		case quo212ShowBYT.MatchString(line):
			m := quo212ShowBYT.FindStringSubmatch(line)
			line = m[1] + add(m[2], quo212StuckBytes) + m[3]
		case quo212ShowFIL.MatchString(line):
			m := quo212ShowFIL.FindStringSubmatch(line)
			line = m[1] + add(m[2], quo212StuckFiles)
		case quo212ShowPRC.MatchString(line):
			m := quo212ShowPRC.FindStringSubmatch(line)
			line = m[1][:len(m[1])-len(m[2])+len(m[2])] + add(m[2], quo212StuckProcs)

			// The column is right-justified: 9 became 10.
			if len(add(m[2], quo212StuckProcs)) > len(m[2]) {
				line = m[1][:len(m[1])-1] + add(m[2], quo212StuckProcs)
			}
		case quo212ShowAST.MatchString(line):
			if !subprocess {
				m := quo212ShowAST.FindStringSubmatch(line)
				line = m[1] + add(m[2], quo212StuckASTs)
			}
		}

		lines[i] = line
	}

	return lines
}

// quo212Differences are the cases whose output is expected to differ
// from VMS's, each with its reason (DEVIATIONS.md's Phase 212 entry has
// them too).
var quo212Differences = map[string]string{
	"TT": "an out-of-band AST enabled on a terminal (IO$_SETMODE with IO$M_OUTBAND) is charged to the AST limit " +
		"on VMS until it is cancelled; govax accepts the request and keeps no AST, so its count is one higher " +
		"on that line. The Ctrl/C and Ctrl/Y lines are VMS's.",
	"RW": "a process past its buffered I/O limit waits in RWAST on both. VMS delivers no AST to it and can't " +
		"delete it: the program's timer AST never ran, STOP left the subprocess there, and its log is " +
		"empty. govax delivers the AST, which is the program's way out, so its subprocess writes its lines " +
		"and ends, and STOP finds no process (corevms's chargeIO). SHOW SYSTEM's lines are each system's.",
	"D5": "a subprocess that a waiting SPAWN made showed 256 bytes fewer of the job's byte limit on VMS than " +
		"its files and the two command interpreters account for: the size of the smallest temporary " +
		"mailbox, which DCL's SPAWN may create to wait by. govax's SPAWN holds nothing. Its other counts " +
		"are VMS's: the AST limit and I/O limits of its creator, the files.",
	"D6": "a subprocess's counts while its creator sat at DCL's prompt: VMS's byte count was 384 under its " +
		"byte limit, the creator's read of the terminal holding its buffer; govax's DCL reads with no " +
		"$QIO request and holds none. Its creator's own lines are VMS's, with the timer queue entry that " +
		"the subprocess's WAIT held.",
}
