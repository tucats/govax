package termscript

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// This file is cases (docs/planning/PHASE-176 - script language.md,
// Decision 6): a script made of named cases, each with its outcome, a
// SETUP block run once before the first case that runs, and the choice of
// which cases run.
//
//	SETUP
//	    TYPE "SET DEFAULT [TESTER]"
//	    WAIT INPUT
//	END SETUP
//
//	CASE R01 "a detached process"
//	    TYPE "RUN/DETACHED LOOP"
//	    WAIT "identification of created process"
//	END CASE
//
// When loading, a CASE and a SETUP stay in the flat list of statements,
// each bracketed by a statement for its first line and one for its END,
// which know each other's place (a span). Run (runner, below) uses them:
// it skips a case that isn't selected, runs SETUP's statements before the
// first case that runs, and, when a statement in a case fails, ends the
// case there and decides what happens next.
//
// A failure in a case ends the case, unless SET FAILURE CONTINUE holds,
// when it is noted and the case goes on (the EDT probes' way, since a
// wait that fails on VMS is often the finding). After a case ends early,
// the keyboard is handed to the operator to put things right, and the
// next case runs once they hand it back; with no one at a keyboard, the
// script stops (Decision 8; subtask 4 puts the script's RECOVER block
// first). A failure outside every case, SETUP's included, follows SET
// FAILURE as it always has.

// An Outcome is how a case ended.
type Outcome string

// The outcomes. NotRun is a case the run never reached, because the
// script stopped (or EXIT ended it) first.
const (
	Passed    Outcome = "passed"
	Failed    Outcome = "failed"
	Recovered Outcome = "recovered"
	Skipped   Outcome = "skipped"
	NotRun    Outcome = "not run"
)

// A Case is one of a script's cases, as the script names it.
type Case struct {
	ID    string // in capitals
	Title string // "" when the CASE line gives none
	Label string // the CASE line's label ("12", or "40.3" for one in a procedure)
}

// A CaseResult is a case and its outcome in a run.
type CaseResult struct {
	Case
	Outcome Outcome
}

// A span is a CASE or SETUP block in the expanded list: the indexes of
// its first statement and of its END's, and, for a case, the case.
type span struct {
	begin, end int
	index      int // the case's place among the script's cases
	c          Case
}

// The rows a CASE's and a SETUP's bracketing statements run. Their work
// is done by the runner, which looks for them; run only notes them, for a
// Statement a test runs itself.
var (
	caseDef     = &stmtDef{run: noteOnly}
	caseEndDef  = &stmtDef{run: noteOnly}
	setupDef    = &stmtDef{run: noteOnly}
	setupEndDef = &stmtDef{run: noteOnly}
)

func noteOnly(s *Session, _ *Statement) error {
	s.begin(nil)

	return nil
}

// isCaseID says whether s can be a case's id: letters, digits, "_", and
// "$", in any order. "-" and "," are kept for selecting cases.
func isCaseID(s string) bool {
	return s != "" && isName("X"+s) // isName refuses a leading digit, which an id may have
}

// caseBlock expands a CASE block: header is its line's tokens, its names
// substituted, end its END CASE line, and body the lines between.
func (x *expander) caseBlock(ln, end srcLine, header []lexeme, body []srcLine, sc *scope, fr *frame) error {
	fail := func(format string, args ...any) error {
		return inFrame(errAt(ln, format, args...), fr)
	}

	if len(header) < 2 || len(header) > 3 || header[1].string || len(header) == 3 && !header[2].string {
		return fail(`CASE is written CASE id "title", the title optional`)
	}

	id := strings.ToUpper(header[1].text)
	if !isCaseID(id) {
		return fail("%q can't be a case's id: an id is letters, digits, _, and $", header[1].text)
	}

	switch {
	case x.inCase != nil:
		return fail("a CASE can't be inside another (case %s, begun at line %s)", x.inCase.c.ID, x.inCase.c.Label)
	case x.inSetup:
		return fail("a CASE can't be inside SETUP")
	}

	if old := x.caseIDs[id]; old != nil {
		return fail("case %s is already the CASE at line %s", id, old.c.Label)
	}

	// The capture's line names the id in capitals, as --rerun reads it.
	text := "CASE " + id
	if len(header) == 3 {
		text = fmt.Sprintf("CASE %s %s", id, quote(header[2].text))
	}

	sp := &span{begin: len(x.out), index: len(x.cases)}
	sp.c = Case{ID: id, Label: label(ln, fr)}

	if len(header) == 3 {
		sp.c.Title = header[2].text
	}

	if err := x.emit(ln, fr, &Statement{Text: text, def: caseDef, Quals: map[string]float64{}, span: sp}); err != nil {
		return err
	}

	x.cases = append(x.cases, sp)
	x.caseIDs[id] = sp
	x.inCase = sp

	if err := x.expandLines(body, sc, fr); err != nil {
		return err
	}

	x.inCase = nil
	sp.end = len(x.out)

	return x.emit(end, fr, &Statement{Text: "END CASE", def: caseEndDef, Quals: map[string]float64{}, span: sp})
}

// setupBlock expands the SETUP block, as caseBlock expands a CASE.
// checkBlocks has made sure it stands in the main script, outside every
// block.
func (x *expander) setupBlock(ln, end srcLine, header []lexeme, body []srcLine, sc *scope, fr *frame) error {
	switch {
	case len(header) != 1:
		return errAt(ln, "SETUP stands alone on its line")
	case x.setup != nil:
		return errAt(ln, "a script has one SETUP block, and this one's is at line %s", x.setup.c.Label)
	case len(x.cases) > 0:
		return errAt(ln, "SETUP comes before the first CASE (line %s)", x.cases[0].c.Label)
	}

	sp := &span{begin: len(x.out)}
	sp.c.Label = label(ln, fr)

	if err := x.emit(ln, fr, &Statement{Text: "SETUP", def: setupDef, Quals: map[string]float64{}, span: sp}); err != nil {
		return err
	}

	x.setup = sp
	x.inSetup = true

	if err := x.expandLines(body, sc, fr); err != nil {
		return err
	}

	x.inSetup = false
	sp.end = len(x.out)

	return x.emit(end, fr, &Statement{Text: "END SETUP", def: setupEndDef, Quals: map[string]float64{}, span: sp})
}

// Cases are the script's cases, in order.
func (sc *Script) Cases() []Case {
	out := make([]Case, len(sc.cases))
	for i, sp := range sc.cases {
		out[i] = sp.c
	}

	return out
}

// --- Selecting cases ---

// A Selection says which of a script's cases run (Decision 6). Each part
// given narrows it: a case runs when it meets every one. The zero value
// runs every case. Statements outside the cases run in every run.
type Selection struct {
	// Cases lists ids and ranges, separated by commas: "R01,R07,P01-P03".
	// A range is the cases from its first id through its last, in the
	// script's order. Empty means every case.
	Cases string

	// From is a case's id: it and every case after it run. Empty means
	// from the first.
	From string

	// Passed are cases that an earlier run passed, which don't run again
	// (--rerun; PassedCases reads them from that run's capture). An id
	// the script doesn't have is ignored.
	Passed []string
}

// Select chooses which cases Run runs. An id in Cases or From that the
// script doesn't have is an error, as is a range that runs backwards; the
// selection is then left as it was.
func (sc *Script) Select(sel Selection) error {
	index := map[string]int{}
	for i, sp := range sc.cases {
		index[sp.c.ID] = i
	}

	find := func(id string) (int, error) {
		id = strings.ToUpper(strings.TrimSpace(id))
		if id == "" {
			return 0, errors.New("a case's id is missing")
		}

		i, ok := index[id]
		if !ok {
			return 0, fmt.Errorf("case %s is not in the script", id)
		}

		return i, nil
	}

	chosen := make([]bool, len(sc.cases))
	for i := range chosen {
		chosen[i] = true
	}

	if strings.TrimSpace(sel.Cases) != "" {
		listed := make([]bool, len(sc.cases))

		for item := range strings.SplitSeq(sel.Cases, ",") {
			first, last, isRange := strings.Cut(item, "-")

			from, err := find(first)
			if err != nil {
				return err
			}

			to := from

			if isRange {
				if to, err = find(last); err != nil {
					return err
				}

				if to < from {
					return fmt.Errorf("the range %s runs backwards: case %s comes before case %s in the script",
						strings.ToUpper(strings.TrimSpace(item)), sc.cases[to].c.ID, sc.cases[from].c.ID)
				}
			}

			for i := from; i <= to; i++ {
				listed[i] = true
			}
		}

		for i := range chosen {
			chosen[i] = chosen[i] && listed[i]
		}
	}

	if strings.TrimSpace(sel.From) != "" {
		from, err := find(sel.From)
		if err != nil {
			return err
		}

		for i := range from {
			chosen[i] = false
		}
	}

	for _, id := range sel.Passed {
		if i, ok := index[strings.ToUpper(id)]; ok {
			chosen[i] = false
		}
	}

	sc.selected = chosen

	return nil
}

// isSelected says whether the case at index i runs.
func (sc *Script) isSelected(i int) bool {
	return sc.selected == nil || sc.selected[i]
}

// passedLine is a capture's line for a case that passed: `# 20 END CASE
// R01 passed`.
var passedLine = regexp.MustCompile(`(?m)^# \S+ END CASE (\S+) passed$`)

// PassedCases are the ids of the cases a capture records as passed, for
// Selection.Passed (--rerun).
func PassedCases(capture string) []string {
	var out []string

	for _, m := range passedLine.FindAllStringSubmatch(strings.ReplaceAll(capture, "\r\n", "\n"), -1) {
		if !slices.Contains(out, m[1]) {
			out = append(out, m[1])
		}
	}

	return out
}

// CaseCounts says how a run's cases ended, for the capture's last lines
// and SCRIPTEND: "5 cases: 3 passed, 1 failed, 1 skipped". Only the
// outcomes some case had are named, in the order of the constants above.
// It is "" for a script with no cases.
func CaseCounts(cases []CaseResult) string {
	if len(cases) == 0 {
		return ""
	}

	counts := map[Outcome]int{}
	for _, c := range cases {
		counts[c.Outcome]++
	}

	var parts []string

	for _, o := range []Outcome{Passed, Failed, Recovered, Skipped, NotRun} {
		if counts[o] > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", counts[o], o))
		}
	}

	what := "cases"
	if len(cases) == 1 {
		what = "case"
	}

	return fmt.Sprintf("%d %s: %s", len(cases), what, strings.Join(parts, ", "))
}

// --- Running ---

// control is how a run of statements ended: on to the next statement,
// the case ended by a failure, or the script ended.
type control int

const (
	goOn control = iota
	endCase
	endScript
)

// runner carries out a Script's statements on a Session: Run's loop.
type runner struct {
	sc       *Script
	s        *Session
	setupRun bool // the SETUP block has run (or the script has none)
}

// all runs the whole list.
func (r *runner) all() {
	sts := r.sc.Statements

	for i := 0; i < len(sts); i++ {
		st := sts[i]

		switch st.def {
		case setupDef:
			// It runs before the first case that runs, if any does.
			i = st.span.end

			continue

		case caseDef:
			if r.runCase(st.span) == endScript {
				return
			}

			i = st.span.end

			continue
		}

		if r.step(st, false) != goOn {
			return
		}
	}
}

// step carries out one statement. In a case, a failure under SET FAILURE
// STOP ends the case; outside one, it ends the script.
func (r *runner) step(st *Statement, inCase bool) control {
	s := r.s

	if s.ctx.Err() != nil {
		_ = s.stop()

		return endScript
	}

	s.stmt = st
	err := st.def.run(s, st)
	s.stmt = nil

	switch {
	case errors.Is(err, errExit), errors.Is(err, errStopped):
		return endScript
	case err != nil && s.failureStop && inCase:
		return endCase
	case err != nil && s.failureStop:
		return endScript
	}

	return goOn
}

// steps carries out the statements from index lo up to hi.
func (r *runner) steps(lo, hi int, inCase bool) control {
	for i := lo; i < hi; i++ {
		if c := r.step(r.sc.Statements[i], inCase); c != goOn {
			return c
		}
	}

	return goOn
}

// noteSpan writes a CASE's or SETUP's line, or its END's, into the
// capture, with text after the statement's own.
func (r *runner) noteSpan(st *Statement, more string) {
	r.s.Pump()
	r.s.event(stmtLabel(st) + " " + st.Text + more)
}

// runCase runs a case, or notes it skipped, and records its outcome.
func (r *runner) runCase(sp *span) control {
	s := r.s
	sts := r.sc.Statements
	result := &s.cases[sp.index]

	if !r.sc.isSelected(sp.index) {
		r.noteSpan(sts[sp.begin], " skipped")
		result.Outcome = Skipped

		return goOn
	}

	if !r.setupRun {
		r.setupRun = true

		if c := r.runSetup(); c != goOn {
			return endScript
		}
	}

	r.noteSpan(sts[sp.begin], "")

	before := len(s.failures)
	c := r.steps(sp.begin+1, sp.end, true)

	result.Outcome = Passed
	if len(s.failures) > before {
		result.Outcome = Failed
	}

	r.noteSpan(sts[sp.end], " "+sp.c.ID+" "+string(result.Outcome))

	switch c {
	case endScript:
		return endScript
	case endCase:
		return r.afterFailure(sp)
	}

	return goOn
}

// runSetup runs the SETUP block, if the script has one. A failure in it
// follows SET FAILURE, as outside a case.
func (r *runner) runSetup() control {
	sp := r.sc.setup
	if sp == nil {
		return goOn
	}

	sts := r.sc.Statements

	r.noteSpan(sts[sp.begin], "")

	if c := r.steps(sp.begin+1, sp.end, false); c != goOn {
		return c
	}

	r.noteSpan(sts[sp.end], "")

	return goOn
}

// afterFailure decides what follows a case a failure ended: the keyboard
// handed to the operator, to put things right before the next case, or,
// with no one at a keyboard, the end of the script.
func (r *runner) afterFailure(sp *span) control {
	s := r.s

	s.Pump()

	handed, err := s.interact("case "+sp.c.ID+" failed - put things right for the next case",
		"case "+sp.c.ID+" failed: the keyboard is handed to the operator")

	switch {
	case err != nil:
		return endScript
	case !handed:
		s.event("case " + sp.c.ID + " failed with no operator at a keyboard to put things right, so the script stops")

		return endScript
	}

	return goOn
}
