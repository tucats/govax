package multitest_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/dclshr"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// The Phase 157 oracle (docs/planning/PHASE-157 - normalized
// messages.md): the msg157 probe's script typed at a multiuser govax's
// console as the probe's driver typed it at VMS 7.1's, and what govax
// sends the terminal compared with what VMS sent in round 2, one SEND at
// a time, as the Phase 150 oracle does (opr150oracle_test.go's opening
// comment).
//
// Each case gives a command a file it can't use (a missing file,
// directory, or device; an output that can't be made; a file of the
// wrong kind) or a command DCL can't parse, then types STS, which shows
// $STATUS and its message. The replay's system is set up as the VAX was:
// MSG157.COM, run from DUA1:[000000], builds DUA1:[MSG157] and its files.
//
// Every piece govax sends is also held to the phase's rule that no Go
// error text reaches a message (msg157GoText).

// msg157Probe is the msg157 probe's directory, from this package's.
var msg157Probe = filepath.Join("..", "..", "testdata", "msg157")

// msg157Pre keeps STS's statuses, which round 2 printed (oracleMasks
// hides the address that round 1's printed): they are compared too.
var msg157Pre = []oracleMask{
	{re: regexp.MustCompile(`STATUS %X`), with: "STATUS=%X"},
}

// msg157Masks are the probe's own masks, after oracleMasks.
var msg157Masks = []oracleMask{
	// The batch job's entry number and its log's banner.
	{re: regexp.MustCompile(`Job MSG157B \(queue SYS\$BATCH, entry \d+\) started`), with: "Job MSG157B (queue SYS$BATCH, entry n) started"},

	// A page break in ANALYZE's report at the terminal: VMS's terminal
	// driver showed its form feed as the blank lines to the next page,
	// as many as its line on the page called for, and govax's terminal
	// sends the form feed itself. Blank lines before either are taken
	// in too.
	{re: regexp.MustCompile(`\n[\n\f]*\n(Analyze (?:Object File|Image) )`), with: "\n<FF>\n$1"},
}

// msg157GoText are the marks of Go's error text, which no message may
// hold (the phase's D.4).
var msg157GoText = regexp.MustCompile(`: open |rms: |diskimage: |lbr: |no such file or directory|%!|: is a directory`)

// msg157Differences are the pieces govax sends otherwise than VMS 7.1
// did, by case and SEND, and why: the run's, govax's own (DEVIATIONS.md),
// and what the phase's later subtasks are to change (by subtask).
var msg157Differences = map[string]string{}

// msg157Differ adds keys, separated by spaces, to msg157Differences, each
// with why.
func msg157Differ(why string, keys string) {
	for k := range strings.FieldsSeq(keys) {
		msg157Differences[k] = why
	}
}

// TestMsg157Oracle replays the msg157 probe's round 2 (this file's
// opening comment).
func TestMsg157Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	want := oracleLog(t, filepath.Join(msg157Probe, "vax", "round2", "msg157.raw"))

	files := map[string]string{}
	for _, name := range []string{"MSG157.COM", "MSG157B.COM"} {
		files[name] = filepath.Join(msg157Probe, strings.ToLower(name))
	}

	s, op := oracleConsole(t, files)

	// GOVAX_TYPE_IMAGE set, TYPE is TYPE.EXE, as on a system volume
	// (msg157TypeImage).
	msg157TypeImage(t, s)

	// MSG157.COM runs from DUA1:[000000], as on the exchange volume, and
	// builds [MSG157] there.
	for _, name := range []string{"MSG157.COM", "MSG157B.COM"} {
		s.Dispatch(fmt.Sprintf("COPY DUA1:[SYSTEM]%s DUA1:[000000]%s", name, name))
	}

	op.Type("@DUA1:[000000]MSG157", "WRITE SYS$OUTPUT \"MSG157 IS SET UP\"")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	if got := op.Transcript(); !strings.Contains(got, "MSG157 IS SET UP") {
		t.Fatalf("the setup:\n%s", got)
	}

	r := newOracleReplay(s, op)

	var ids []string

	for _, c := range oracleScript(t, filepath.Join(msg157Probe, "msg157.script")) {
		for i := range c.steps {
			// B01's 30 seconds for the batch job are the replay's 3.
			if c.steps[i].op == "SLEEP" {
				c.steps[i].ms = min(c.steps[i].ms, 3000)
			}
		}

		ids = append(ids, c.id)
		r.add(c)
	}

	start := time.Now()

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	t.Logf("the replay took %s", time.Since(start))

	got := r.pieces()

	// MSG157_LOG, set, names a file for govax's bytes; MSG157_DIFFS one
	// for each piece that differs, both sides, to look at.
	if out := os.Getenv("MSG157_LOG"); out != "" {
		_ = os.WriteFile(out, []byte(op.RawOutput()), 0o600)
	}

	rules := oracleRules{pre: msg157Pre, masks: msg157Masks, differences: msg157Differences}

	if out := os.Getenv("MSG157_DIFFS"); out != "" {
		msg157WriteDiffs(out, rules, ids, want, got)
	}

	// A piece listed as a difference is one the phase has still to
	// change; any other has no Go text.
	for _, id := range ids {
		for i, piece := range got[id] {
			if _, listed := msg157Differences[fmt.Sprintf("%s#%d", id, i+1)]; listed {
				continue
			}

			if m := msg157GoText.FindString(piece); m != "" {
				t.Errorf("%s#%d holds Go's error text (%q):\n%s", id, i+1, m, rules.canon(piece))
			}
		}
	}

	oracleCompareWith(t, rules, ids, want, got)
}

// msg157TypeImage gives s a SYS$SYSTEM that holds TYPE.EXE, so that DCL
// runs it for TYPE, when the environment variable GOVAX_TYPE_IMAGE is set
// (as console.InstallTypeImage does for the console's oracles): a volume
// of its own on DUA7, [SYSEXE]TYPE.EXE copied there from the committed
// image, and SYS$SYSTEM a system logical name for the directory.
func msg157TypeImage(t *testing.T, s *multitest.System) {
	t.Helper()

	if os.Getenv("GOVAX_TYPE_IMAGE") == "" {
		return
	}

	dir := t.TempDir()
	image := filepath.Join(dir, "type.exe")

	if err := os.WriteFile(image, dclshr.TypeImage(), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, line := range []string{
		`INITIALIZE/CONTAINER "` + filepath.Join(dir, "sys.dsk") + `" /DEVICE=RD51 TYPESYS`,
		`MOUNT/WRITE DUA7 "` + filepath.Join(dir, "sys.dsk") + `"`,
		"CREATE/DIRECTORY DUA7:[SYSEXE]",
		`COPY/BINARY "` + image + `"/HOST DUA7:[SYSEXE]TYPE.EXE/QUIET`,
		"SET SECURITY/PROTECTION=(S:RWE,O:RWE,G:RE,W:RE) DUA7:[000000]SYSEXE.DIR",
		"SET SECURITY/PROTECTION=(S:RWE,O:RWE,G:RE,W:RE) DUA7:[SYSEXE]TYPE.EXE",
		"DEFINE/SYSTEM/EXECUTIVE_MODE SYS$SYSTEM DUA7:[SYSEXE]",
	} {
		if out := s.Dispatch(line); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Fatalf("%s: %s", line, out)
		}
	}
}

// msg157WriteDiffs writes to path each piece of got that differs from
// want's, both sides, and the keys alone at the end.
func msg157WriteDiffs(path string, rules oracleRules, ids []string, want, got map[string][]string) {
	var (
		b    strings.Builder
		keys []string
	)

	for _, id := range ids {
		w, g := want[id], got[id]
		for i := range min(len(w), len(g)) {
			wc, gc := rules.canon(w[i]), rules.canon(g[i])
			if wc == gc {
				continue
			}

			key := fmt.Sprintf("%s#%d", id, i+1)
			keys = append(keys, key)
			fmt.Fprintf(&b, "==== %s\n---- VMS\n%s---- govax\n%s\n", key, wc, gc)
		}
	}

	sort.Strings(keys)
	fmt.Fprintf(&b, "==== keys (%d)\n%s\n", len(keys), strings.Join(keys, " "))

	_ = os.WriteFile(path, []byte(b.String()), 0o600)
}

// The pieces the phase's later subtasks are to change, by subtask (each
// subtask takes its own off this list as it makes them VMS's).
func init() {
	msg157Differ("govax's own: PRINT is the console's expression command, and govax has no print queues (a question for the author)",
		"F29#1 F29#2 F29#3 F29#4 F29#5 F29#6")
	msg157Differ("govax's own: LIBRARY/LIST's creator is govax's librarian, not VMS's (Librarian T09-20)",
		"K03#7")
	msg157Differ("the run's: the replay has no system volume, and govax's system root is [SYSTEM.], not VMS's [SYS0.SYSCOMMON.]",
		"K05#1 K05#5 K05#7")
	msg157Differ("govax's own: MOUNT makes the device a container is mounted on, so DUA999 is one it may make, and its second parameter is a container file, not a label",
		"K08#3 K08#4")
	msg157Differ("the run's: the replay's system has DUA1 alone; the VAX has its disks",
		"S00#3")
	msg157Differ("the run's: the directory's files differ (the replay has no MSG157H.COM; file IDs and sizes), and VMS's heading names the volume's logical name, GOVAX$DUA1",
		"D04#1 B01#2")
}
