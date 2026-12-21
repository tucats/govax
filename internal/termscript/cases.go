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
// the script's RECOVER block runs (flow.go), and if it brings the session
// back the case is recovered and the next one runs. If there is no
// RECOVER, or it fails too, the keyboard is handed to the operator to put
// things right, and the next case runs once they hand it back; with no
// one at a keyboard, the script stops (Decision 8). A failure outside
// every case, SETUP's included, follows SET FAILURE as it always has.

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
	case x.inRecover:
		return fail("a CASE can't be inside RECOVER")
	case x.inCleanup:
		return fail("a CASE can't be inside CLEANUP")
	case x.inWait > 0:
		return fail("a CASE can't be inside a WAIT FIRST")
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
func (sc *Script) Select(sel Selection) error { return sc.selectIn(sel, "the script") }

// Select chooses which of a probe's cases run: its scripts' cases, in
// order, as Script.Select chooses a script's. An id two of its scripts
// share names the first's.
func (lp *LoadedProbe) Select(sel Selection) error {
	all := &Script{}
	for _, sc := range lp.Scripts {
		all.cases = append(all.cases, sc.cases...)
	}

	if err := all.selectIn(sel, "the probe's scripts"); err != nil {
		return err
	}

	at := 0

	for _, sc := range lp.Scripts {
		sc.selected = all.selected[at : at+len(sc.cases)]
		at += len(sc.cases)
	}

	return nil
}

// selectIn is Select, what naming where the cases are for an error's
// text ("case R09 is not in the script").
func (sc *Script) selectIn(sel Selection, what string) error {
	index := map[string]int{}
	for i, sp := range sc.cases {
		if _, ok := index[sp.c.ID]; !ok {
			index[sp.c.ID] = i
		}
	}

	find := func(id string) (int, error) {
		id = strings.ToUpper(strings.TrimSpace(id))
		if id == "" {
			return 0, errors.New("a case's id is missing")
		}

		i, ok := index[id]
		if !ok {
			return 0, fmt.Errorf("case %s is not in %s", id, what)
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
					return fmt.Errorf("the range %s runs backwards: case %s comes before case %s in %s",
						strings.ToUpper(strings.TrimSpace(item)), sc.cases[to].c.ID, sc.cases[from].c.ID, what)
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
// the block (a case, or the recovery) ended by a failure, the script
// ended, or the script to end for a WATCH ... STOP, the keyboard handed
// over first. elseRuns is step's alone: the wait wasn't met, and its ELSE
// runs (flow.go).
type control int

const (
	goOn control = iota
	endCase
	endScript
	stopScript
	elseRuns
)

// mode is the kind of block statements run in, which decides what a
// failure does.
type mode int

const (
	atTop     mode = iota // outside every case, SETUP included: SET FAILURE decides
	inCase                // in a case: under SET FAILURE STOP the case ends
	inRecover             // in RECOVER: any failure ends the recovery
)

// runner carries out a Script's statements on a Session: Run's loop.
type runner struct {
	sc       *Script
	s        *Session
	setupRun bool   // the SETUP block has run (or the script has none)
	stopper  *watch // the WATCH ... STOP whose text was seen

	// caseBase is where the script's cases begin among the session's:
	// 0 for a script run alone, more for a probe's later scripts
	// (LoadedProbe.Run).
	caseBase int
}

// all runs the whole list.
func (r *runner) all() {
	if r.run(0, len(r.sc.Statements), atTop) == stopScript {
		r.stopForWatch()
	}
}

// step carries out one statement, then looks for a watched text, and says
// what comes next. A watch's FAIL ends the case or the recovery at once;
// outside them it follows SET FAILURE. Any other failure ends a recovery,
// and, under SET FAILURE STOP, a case or (outside one) the script.
func (r *runner) step(st *Statement, m mode) control {
	s := r.s

	if s.ctx.Err() != nil {
		_ = s.stop()

		return endScript
	}

	s.stmt = st
	s.otherwise = ""

	if st.orElse != nil {
		s.otherwise = "its ELSE runs"
	}

	err := st.def.run(s, st)

	if s.tripped == nil && !errors.Is(err, errExit) && !errors.Is(err, errStopped) {
		if werr := s.checkWatches(); werr != nil {
			err = werr
		}
	}

	s.stmt = nil
	s.otherwise = ""

	if w := s.tripped; w != nil {
		s.tripped = nil

		// A connection's WATCH ... HALTED says the target no longer
		// runs, wherever it is seen (the script, a probe's steps, a
		// CLEANUP): nothing more is typed at it but the connection's
		// HALTED block.
		if w.halted {
			s.halted = true
		}

		switch {
		case w.stop, w.halted:
			r.stopper = w

			return stopScript
		case m != atTop:
			return endCase
		case s.failureStop:
			return endScript
		}

		return goOn
	}

	switch {
	case errors.Is(err, errExit), errors.Is(err, errStopped):
		return endScript
	case errors.Is(err, errUnmet):
		return elseRuns
	case err != nil && m == inRecover:
		return endCase
	case err != nil && s.failureStop && m == inCase:
		return endCase
	case err != nil && s.failureStop:
		return endScript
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
	result := &s.cases[r.caseBase+sp.index]

	if !r.sc.isSelected(sp.index) {
		r.noteSpan(sts[sp.begin], " skipped")
		result.Outcome = Skipped

		return goOn
	}

	if !r.setupRun {
		r.setupRun = true

		if c := r.runSetup(); c != goOn {
			return c
		}
	}

	r.noteSpan(sts[sp.begin], "")

	before := len(s.failures)
	c := r.run(sp.begin+1, sp.end, inCase)

	result.Outcome = Passed
	if len(s.failures) > before {
		result.Outcome = Failed
	}

	// A case a failure ended is recovered, if the script says how.
	recovery := goOn
	if c == endCase && r.sc.recover != nil {
		recovery = r.runRecover()
		if recovery == goOn {
			result.Outcome = Recovered
		}
	}

	r.noteSpan(sts[sp.end], " "+sp.c.ID+" "+string(result.Outcome))

	switch {
	case c == endScript || c == stopScript:
		return c
	case c != endCase || result.Outcome == Recovered:
		return goOn
	case recovery == endScript || recovery == stopScript:
		return recovery
	}

	return r.afterFailure(sp, r.sc.recover != nil)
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

	if c := r.run(sp.begin+1, sp.end, atTop); c != goOn {
		return c
	}

	r.noteSpan(sts[sp.end], "")

	return goOn
}

// afterFailure decides what follows a case a failure ended, when there is
// no RECOVER block or it failed too (recoveryFailed): the keyboard handed
// to the operator, to put things right before the next case, or, with no
// one at a keyboard, the end of the script.
func (r *runner) afterFailure(sp *span, recoveryFailed bool) control {
	s := r.s

	s.Pump()

	what, with := "case "+sp.c.ID+" failed", " with"
	if recoveryFailed {
		what, with = what+", and so did the recovery", ", with"
	}

	handed, err := s.interact(what+" - put things right for the next case", what+": the keyboard is handed to the operator")

	switch {
	case err != nil:
		return endScript
	case !handed:
		s.event(what + with + " no operator at a keyboard to put things right, so the script stops")

		return endScript
	}

	return goOn
}
