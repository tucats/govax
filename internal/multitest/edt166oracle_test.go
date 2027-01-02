package multitest_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/testproc"
)

// The EDT probe's oracle (docs/planning/PHASE-166 - EDT plan and core.md,
// subtask 6). testdata/edt166's three scripts typed their keys at VMS 7.1
// on simh, and vax/*.capture is what VMS sent. TestEDT166Oracle types the
// same keys at govax's driven console, each when the terminal reads (so
// that timing plays no part: the scripts' WAITs and SLEEPs are dropped),
// and holds what govax writes after each key typed to what VMS wrote,
// case by case. The three run in turn on one system, as they ran on the
// VAX, each using the files the one before left.

// edt166Scripts are the probe's scripts and their captures, in the order
// they ran.
var edt166Scripts = []string{"edt166", "edt166b", "edt166c"}

// edt166Theirs are the cases whose output differs from VMS's for a
// reason, with the reason: what isn't EDT's, or a choice of govax's. The
// oracle reports them and doesn't fail; every other case must match, and
// a case listed must still differ (staleText).
var edt166Theirs = map[string]string{
	"edt166 S01": "the VAX's own setup (its terminal's speed, INSTALL LIST, no SYS$LOGIN on the console)",

	// SHOW VERSION is govax's own (Phase 166's Decision 13).
	"edt166 V01": "SHOW VERSION is govax's (Decision 13)",

	// CREATE/FDL's indexed file's size, in DIRECTORY's listing.
	"edt166 Z01": "IDX.DAT's size, not EDT's",

	// The VAX's spoiled B11 left a journal behind, which C00's DELETE
	// found; govax's B11 left none.
	"edt166c C00": "edt166b B11's journal, spoiled on the VAX",

	// Not EDT's: DUMP's layout (its form feed, its columns at 80) and a
	// file's allocation (3 blocks on the VAX, the volume's cluster), and
	// CREATE/FDL's indexed file's EOF.
	"edt166 N01":  "DUMP's layout and the file's allocation, not EDT's",
	"edt166b B07": "DUMP's layout and the file's allocation, not EDT's",
	"edt166b B08": "DUMP's layout and the file's allocation, not EDT's",
	"edt166 F01":  "CREATE/FDL's indexed file's EOF block, not EDT's",

	// The VAX's run spoiled here: its keys went on into B10's insert
	// state, where nothing was echoed; edt166c runs B10 to B12 again.
	"edt166b B11": "spoiled on the VAX (edt166c's B11 is its rerun)",
}

// edt166Recover are the keys typed before a script, outside its cases,
// to bring the console to where the VAX was when the script began.
// edt166b's B10 left EDT in INSERT's insert state, where its B11 stayed
// on the VAX too (the case its keys spoiled); edt166c began at a new
// login, so here a Ctrl/Z ends the insert and QUIT the session.
var edt166Recover = map[string]string{
	"edt166c": "WAIT INPUT\nKEY CTRL/Z\nWAIT INPUT\nTYPE \"QUIT\"\n",
}

// edt166Statement matches a capture's statement line: its label (a
// line's number, or "40.3" for a statement in a procedure), word, and the
// rest.
var edt166Statement = regexp.MustCompile(`^# ([\d.]+) (TYPE|KEY|NOTE|CASE|WAIT|SLEEP|INTERACT|SET|SEND)\b ?(.*)$`)

// caseStart reads a capture's statement line, its word and the rest, as
// the start of a case, in either form (docs/planning/PHASE-176 - script
// language.md, Decision 6): the probes' `NOTE "CASE S01 title"`, or a
// CASE block's `CASE S01 "title"`. A case noted as skipped didn't start.
func caseStart(word, rest string) (string, bool) {
	switch word {
	case "NOTE":
		id, ok := strings.CutPrefix(strings.Trim(rest, `"`), "CASE ")
		if !ok {
			return "", false
		}

		id, _, _ = strings.Cut(id, " ")

		return id, true

	case "CASE":
		if strings.HasSuffix(rest, " skipped") {
			return "", false
		}

		id, _, _ := strings.Cut(rest, " ")

		return id, true
	}

	return "", false
}

// edt166Convert is a probe script with its keys typed when the terminal
// reads: each TYPE and KEY after a WAIT INPUT, its NOTEs kept, the rest
// (its pacing, its WAITs, the INTERACT) dropped; recover is typed first.
func edt166Convert(name, src, recover string) string {
	var out strings.Builder

	out.WriteString("NOTE \"SCRIPT " + name + "\"\n")
	out.WriteString(recover)

	for _, line := range strings.Split(src, "\n") {
		word, _, _ := strings.Cut(strings.TrimSpace(line), " ")

		switch word {
		case "TYPE", "KEY":
			out.WriteString("WAIT INPUT\n" + line + "\n")
		case "NOTE":
			// What the last key brought is the last case's: the NOTE
			// waits for it, as the probe's WAITs did.
			out.WriteString("WAIT INPUT\n" + line + "\n")
		}
	}

	out.WriteString("WAIT INPUT\n")

	return out.String()
}

// edt166Step is a key typed (a TYPE or KEY statement) and what came after
// it, up to the next.
type edt166Step struct {
	statement string
	output    string
}

// edt166Split splits a capture into its cases: each case's steps, by the
// case's identifier (S01, E01, ...).
func edt166Split(t *testing.T, capture string) (map[string][]edt166Step, []string) {
	t.Helper()

	cases := map[string][]edt166Step{}

	var (
		order   []string
		current string
		pending []string // the capture lines of the last step's output
	)

	flush := func() {
		steps := cases[current]
		if len(steps) == 0 || len(pending) == 0 {
			pending = nil

			return
		}

		out, err := termscript.DecodeCapture(strings.Join(pending, "\n") + "\n")
		if err != nil {
			t.Fatalf("case %s: %v", current, err)
		}

		steps[len(steps)-1].output += string(out)
		pending = nil
	}

	for _, line := range strings.Split(capture, "\n") {
		if line == "" {
			continue
		}

		if !strings.HasPrefix(line, "#") {
			pending = append(pending, line)

			continue
		}

		m := edt166Statement.FindStringSubmatch(line)
		if m == nil {
			continue
		}

		if id, ok := caseStart(m[2], m[3]); ok {
			flush()

			current = id
			order = append(order, id)

			continue
		}

		switch m[2] {
		case "TYPE", "KEY":
			flush()

			if current != "" {
				cases[current] = append(cases[current], edt166Step{statement: m[2] + " " + m[3]})
			}
		}
	}

	flush()

	return cases, order
}

// edt166Normal is what the oracle reads as any: a date and time, its day
// two characters (VMS pads a one-digit day with a blank, which goes with
// it, so that a run on any day of the month lines up with the capture), a
// file ID, and Ctrl/T's status line.
var edt166Normal = []struct {
	re   *regexp.Regexp
	with string
}{
	{regexp.MustCompile(`[ \d]\d-[A-Z]{3}-\d{4} \d\d:\d\d:\d\d(\.\d\d)?`), "<time>"},
	{regexp.MustCompile(`File ID \(\d+,\d+,\d+\)`), "File ID (<fid>)"},
	{regexp.MustCompile(`(?m)^\S+::\S+ +\d\d:\d\d:\d\d .*$`), "<ctrl/t>"},
}

// edt166Normalize is s as the oracle compares it: its NULs (the
// terminal's fill) dropped, each run of CRs and LFs that holds an LF made
// one LF, as TestTT143Compare compares (line mode's bytes are held to
// VMS's exactly by internal/edt's tests and TestEDTLineModeBytes), and
// what edt166Normal reads as any replaced. DCL's prompt is compared as it
// is, govax writing it as VMS does (docs/planning/PHASE-177 -
// connections.md, subtask 3).
func edt166Normalize(s string) string {
	s = strings.ReplaceAll(s, "\x00", "")
	s = edt166Newlines.ReplaceAllString(s, "\n")

	for _, n := range edt166Normal {
		s = n.re.ReplaceAllString(s, n.with)
	}

	return s
}

// edt166Newlines is a run of CRs and LFs that holds an LF.
var edt166Newlines = regexp.MustCompile(`[\r\n]*\n[\r\n]*`)

// edt166Parts splits the run's capture at the NOTEs naming its scripts.
func edt166Parts(capture string) map[string]string {
	parts := map[string]string{}
	name := ""

	for _, line := range strings.SplitAfter(capture, "\n") {
		if m := edt166Statement.FindStringSubmatch(strings.TrimSuffix(line, "\n")); m != nil && m[2] == "NOTE" {
			if n, ok := strings.CutPrefix(strings.Trim(m[3], `"`), "SCRIPT "); ok {
				name = n

				continue
			}
		}

		parts[name] += line
	}

	return parts
}

// TestEDT166Oracle runs the probe's scripts at govax and compares.
func TestEDT166Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	runEDTOracle(t, edtOracle{
		dir:     filepath.Join("..", "..", "testdata", "edt166"),
		scripts: edt166Scripts,
		theirs:  edt166Theirs,
		recover: edt166Recover,
		dump:    "GOVAX_EDT166_DUMP",
	})
}

// edtOracle is an EDT probe's oracle: its directory, its scripts in the
// order they ran, the cases that differ for a reason (theirs), the steps
// left out of a case's comparison (skip), the keys typed before a script
// (recover), and the environment variable naming a directory to write both
// sides of each case that differs to.
type edtOracle struct {
	dir     string
	scripts []string
	theirs  map[string]string
	skip    map[string]edtSkip
	recover map[string]string
	dump    string

	// unset is, by case, a line number VMS's output shows that VMS left
	// unset (memory it hadn't written), and what govax shows in its place:
	// VMS's is replaced before the case is compared.
	unset map[string][2]string

	// run runs the scripts as one; nil runs them at a driven console
	// (consoleOracleRun).
	run oracleRun
}

// edtSkip is steps a case is compared without, on both sides: those whose
// statement begins with one of statements (TYPE "DUMP), with the reason.
// Under the key "*" they are left out of every case.
type edtSkip struct {
	statements []string
	why        string
}

// skipped is a case's steps without those o.skip leaves out of case key.
func (o edtOracle) skipped(key string, steps []edt166Step) []edt166Step {
	var kept []edt166Step

	for _, st := range steps {
		drop := false

		for _, k := range []string{"*", key} {
			for _, prefix := range o.skip[k].statements {
				if strings.HasPrefix(st.statement, prefix) {
					drop = true
				}
			}
		}

		if !drop {
			kept = append(kept, st)
		}
	}

	return kept
}

// runEDTOracle types an EDT probe's scripts at a driven console, one
// after another on one system, and holds each case's output to the
// VAX's capture of it.
func runEDTOracle(t *testing.T, o edtOracle) {
	t.Helper()

	run := o.run
	if run == nil {
		run = consoleOracleRun
	}

	// The scripts are typed as one, as the console's session ends with a
	// script: each begins with a NOTE naming it, where its part of the
	// capture begins.
	script := "SET FAILURE CONTINUE\n"

	for _, name := range o.scripts {
		src, err := os.ReadFile(filepath.Join(o.dir, name+".script"))
		if err != nil {
			t.Fatal(err)
		}

		script += edt166Convert(name, string(src), o.recover[name])
	}

	r := run(t, multitest.Options{SystemVolume: true}, script)
	if !r.OK() {
		t.Errorf("%v", r.Failures)
	}

	parts := edt166Parts(r.Capture)

	var (
		failed   []string
		reported []string
	)

	// differing is every case that differs, so a case o.theirs lists that
	// now matches VMS is caught (staleText).
	differing := map[string]bool{}

	for _, name := range o.scripts {
		vax, err := os.ReadFile(filepath.Join(o.dir, "vax", name+".capture"))
		if err != nil {
			t.Fatal(err)
		}

		want, order := edt166Split(t, string(vax))
		got, _ := edt166Split(t, parts[name])

		for _, id := range order {
			key := name + " " + id
			wantSteps, gotSteps := o.skipped(key, want[id]), o.skipped(key, got[id])

			if u, ok := o.unset[key]; ok {
				for i := range wantSteps {
					wantSteps[i].output = strings.ReplaceAll(wantSteps[i].output, u[0], u[1])
				}
			}
			diff := edt166Compare(wantSteps, gotSteps)

			if dir := os.Getenv(o.dump); dir != "" && diff != "" {
				// Both sides of a case that differs, whole, for a diff.
				w, _ := edt166Join(wantSteps)
				g, _ := edt166Join(gotSteps)
				_ = os.WriteFile(filepath.Join(dir, key+".vms"), []byte(w), 0o644)
				_ = os.WriteFile(filepath.Join(dir, key+".govax"), []byte(g), 0o644)
			}

			if diff != "" {
				differing[key] = true
			}

			switch {
			case diff == "":
			case o.theirs[key] != "":
				reported = append(reported, fmt.Sprintf("%s (%s):\n%s", key, o.theirs[key], diff))
			default:
				failed = append(failed, key+":\n"+diff)
			}
		}
	}

	sort.Strings(reported)

	for _, r := range reported {
		t.Logf("differs, as expected: %s", r)
	}

	for key, sk := range o.skip {
		t.Logf("compared without %q in %s: %s", sk.statements, key, sk.why)
	}

	for _, f := range failed {
		t.Errorf("differs from VMS: %s", f)
	}

	staleText(t, o.theirs, differing)
}

// staleText fails the test for each case theirs lists as differing for a
// reason that matches VMS now: the list is to be kept honest, a case
// coming off it once a later change makes it match.
func staleText(t *testing.T, theirs map[string]string, differing map[string]bool) {
	t.Helper()

	for key := range theirs {
		if !differing[key] {
			t.Errorf("%s matches VMS: take it off the oracle's list of cases that differ", key)
		}
	}
}

// stalePictures is staleText for the lists of pictures that differ
// (edt169Theirs): each picture listed must still differ, and a case
// listed under 0 must still differ somewhere. differing is, by case that
// differs, 0 and the pictures that differ (differingPictures).
func stalePictures(t *testing.T, theirs map[string]map[int]string, differing map[string][]int) {
	t.Helper()

	for key, reasons := range theirs {
		for n := range reasons {
			if slices.Contains(differing[key], n) {
				continue
			}

			if n == 0 {
				t.Errorf("%s matches VMS: take it off the oracle's list of cases that differ", key)
			} else {
				t.Errorf("%s's picture %d matches VMS: take it off the oracle's list of pictures that differ", key, n)
			}
		}
	}
}

// differingPictures is a case's entry in stalePictures' differing: 0,
// for the case, and the pictures edt169Compare found differing.
func differingPictures(which []int) []int {
	return append([]int{0}, which...)
}

// edt166Compare is how govax's case differs from VMS's, "" if it
// doesn't. The case is compared whole, its steps' output joined: where
// an echo's line ends falls before or after the next key, as the reads
// prompt (a CREATE's data line, a procedure's), which is DCL's, not
// EDT's. The difference shown is the first, with the key it followed.
func edt166Compare(want, got []edt166Step) string {
	w, wAt := edt166Join(want)
	g, gAt := edt166Join(got)

	if w == g {
		return ""
	}

	n := 0
	for n < min(len(w), len(g)) && w[n] == g[n] {
		n++
	}

	start := max(0, n-80)

	return fmt.Sprintf("  after %s (VMS's %s):\n    govax %q\n    VMS   %q\n",
		gAt(n), wAt(n), g[start:min(len(g), n+240)], w[start:min(len(w), n+240)])
}

// edt166Join is a case's steps' output joined and normalized, and the
// statement whose output holds a given offset of it.
func edt166Join(steps []edt166Step) (string, func(int) string) {
	var (
		raw  strings.Builder
		ends []int
	)

	for _, st := range steps {
		raw.WriteString(st.output)
		ends = append(ends, len(edt166Normalize(raw.String())))
	}

	at := func(n int) string {
		for i, e := range ends {
			if n < e {
				return steps[i].statement
			}
		}

		return "the end"
	}

	return edt166Normalize(raw.String()), at
}
