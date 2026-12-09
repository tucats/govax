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
	msg157Differ("subtask 8 (DCL's own messages)",
		"B01#2 D03#1 D03#2 D04#1 D04#2 D06#1 D06#3 D08#3 D08#5 D30#1 D32#1 D32#2 D35#1 D35#2")
	msg157Differ("subtask 6 (the file commands)",
		"F01#5 F01#6 F02#1 F02#2 F02#3 F02#4 F02#5 F02#6 F03#3 F03#5 F04#2 F04#3 F04#4 F04#5 F04#6 "+
			"F05#1 F05#3 F05#5 F05#6 F06#1 F06#2 F06#3 F06#4 F06#5 F06#6 F07#4 F08#2 F08#4 F08#5 F08#6 "+
			"F10#3 F10#5 F11#2 F11#3 F11#4 F11#5 F11#6 F12#2 F12#3 F12#4 F12#6 F13#2 F13#4 F13#5 F13#6 "+
			"F14#3 F14#5 F15#5 F15#6 F16#5 F16#6 F17#1 F17#2 F17#3 F17#4 F17#5 F17#6 F18#5 F19#1 F19#2 "+
			"F19#3 F19#4 F19#5 F19#6 F20#2 F20#4 F20#5 F20#6 F21#5 F21#6 F22#3 F22#4 F22#5 F22#6 F28#5 "+
			"F29#1 F29#2 F29#3 F29#4 F29#5 F29#6 F35#1")
	msg157Differ("subtask 4 (MACRO)",
		"F23#5 F32#5")
	msg157Differ("subtask 5 (LINK, LIBRARY, ANALYZE)",
		"F24#2 F24#4 F24#5 F24#6 F25#2 F25#4 F25#6 F26#1 F26#2 F26#3 F26#4 F26#5 F26#6 F27#1 F27#2 "+
			"F27#3 F27#4 F27#5 F27#6 F30#2 F30#4 F30#5 F30#6 F31#2 F31#4 F31#5 F31#6 F33#1 F33#2 F33#3 "+
			"F33#4 F33#5 F33#6 F34#2 F34#4 F34#6 F36#2")
	msg157Differ("subtask 5 (files of the wrong kind)",
		"K01#1 K01#2 K01#3 K01#4 K01#5 K01#6 K01#7 K01#8 K01#9 K01#10 K02#1 K02#2 K02#3 K02#4 "+
			"K02#5 K02#6 K02#7 K02#8 K02#9 K02#10 K02#12 K02#13 K02#14 K03#1 K03#2 K03#3 K03#4 K03#5 "+
			"K03#6 K03#7 K03#8 K03#9 K03#10 K03#11 K03#12 K03#14 K03#15 K03#16 K04#1 K04#2 K04#3 K04#4 "+
			"K04#5 K04#6 K04#7 K04#8 K04#9 K04#10")
	msg157Differ("subtask 6 (RUN of files that aren't images)",
		"K05#1 K05#2 K05#3 K05#4 K05#5 K05#6 K05#7 K05#8")
	msg157Differ("subtask 4 (MACRO's diagnostics)",
		"K06#1 K06#2 K06#3 K06#4")
	msg157Differ("subtask 7 (MOUNT, DISMOUNT, INITIALIZE)",
		"K08#1 K08#2 K08#3 K08#4 K08#5 K08#6 K08#7 K08#8 K08#9 K08#10")
	msg157Differ("subtask 6 (the file commands' outputs)",
		"O01#1 O01#2 O01#3 O01#4 O02#1 O02#3 O02#4 O03#1 O03#2 O03#3 O03#4 O04#1 O04#2 O04#3 O04#4 "+
			"O13#1 O13#2 O13#3 O13#4 O14#1 O14#2 O14#3 O14#4 O15#1 O15#2 O15#3 O15#4 O16#1 O16#2 O16#3 "+
			"O16#4 O17#1 O17#2 O17#3 O17#4 O18#3 O18#4 O19#1 O19#2 O19#3 O19#4 O20#1 O20#2 O20#3 O20#4")
	msg157Differ("subtask 4 (MACRO's outputs)",
		"O05#1 O05#2 O05#3 O05#4 O06#1 O06#2 O06#3 O06#4")
	msg157Differ("subtask 5 (LINK's, LIBRARY's, ANALYZE's outputs)",
		"O07#1 O07#2 O07#3 O07#4 O08#1 O08#2 O08#3 O08#4 O09#1 O09#2 O09#3 O09#4 O10#1 O10#2 O10#3 "+
			"O10#4 O11#1 O11#2 O11#3 O11#4 O12#1 O12#2 O12#3 O12#4")
	msg157Differ("the run's: the replay's system has DUA1 alone; the VAX has its disks",
		"S00#3")
	msg157Differ("subtasks 4 to 6 (wildcards that match nothing)",
		"W01#7 W01#8 W01#12 W01#15 W01#16 W01#17 W01#18 W01#19 W01#20 W01#21 W01#23 W01#24 W01#25 "+
			"W01#26")
}
