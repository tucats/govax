package termscript

import (
	"context"
	"errors"
	"slices"
	"testing"
)

// The tests of cases (cases.go, the phase doc's Decision 6). Each
// expected listing and capture was worked out by hand from the decisions
// and the echo terminal's replies before the first run.

// echoTerm is a fake DCL: each line typed is echoed, with CR LF, and
// followed by a "$ " prompt, at once, the session then waiting for input.
type echoTerm struct{ *fakeTerm }

func newEcho() *echoTerm { return &echoTerm{newFake("$ ", true)} }

func (e *echoTerm) Feed(keys []byte) {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.fed = append(e.fed, keys...)

	for _, k := range keys {
		if k != '\r' {
			e.pending = append(e.pending, k)

			continue
		}

		e.out = append(e.out, e.pending...)
		e.out = append(e.out, "\r\n$ "...)
		e.pending = nil
	}

	e.waiting = true
	e.signal()
}

// loadRun expands src, applies sel, and runs it on term.
func loadRun(t *testing.T, term Terminal, opts Options, sel Selection, src string) *Result {
	t.Helper()

	sc := load(t, src, nil, "")
	if err := sc.Select(sel); err != nil {
		t.Fatal(err)
	}

	return sc.Run(NewSession(term, opts))
}

// wantCases compares a result's cases' outcomes, as "ID outcome".
func wantCases(t *testing.T, r *Result, want ...string) {
	t.Helper()

	got := make([]string, len(r.Cases))
	for i, c := range r.Cases {
		got[i] = c.ID + " " + string(c.Outcome)
	}

	if !slices.Equal(got, want) {
		t.Errorf("cases %q, want %q", got, want)
	}
}

// TestExpandCases: CASE and SETUP stay in the list, bracketed by their
// first lines and their ENDs; a case's id is in capitals, and a CASE in a
// procedure called in a FOR makes a case at each call (ana163's
// templates).
func TestExpandCases(t *testing.T) {
	t.Parallel()

	sc := load(t, `PROCEDURE DAMAGED n
    CASE V<$n>A "volume <$n>"
        TYPE "ANALYZE <$n>"
    END CASE
END PROCEDURE
SETUP
    TYPE "SET DEFAULT [X]"
END SETUP
CASE r01
    TYPE "A"
END CASE
FOR n IN 1 2
    DAMAGED <$n>
END FOR
TYPE "LOGOUT"
`, nil, "")

	wantListing(t, sc,
		"6 SETUP",
		`7 TYPE "SET DEFAULT [X]"`,
		"8 END SETUP",
		"9 CASE R01",
		`10 TYPE "A"`,
		"11 END CASE",
		"13 DAMAGED 1",
		`13.1 CASE V1A "volume 1"`,
		`13.2 TYPE "ANALYZE 1"`,
		"13.3 END CASE",
		"13 DAMAGED 2",
		`13.1 CASE V2A "volume 2"`,
		`13.2 TYPE "ANALYZE 2"`,
		"13.3 END CASE",
		`15 TYPE "LOGOUT"`,
	)

	want := []Case{{ID: "R01", Label: "9"}, {ID: "V1A", Title: "volume 1", Label: "13.1"}, {ID: "V2A", Title: "volume 2", Label: "13.1"}}
	if got := sc.Cases(); !slices.Equal(got, want) {
		t.Errorf("cases %v, want %v", got, want)
	}
}

// TestCaseErrors: the errors only cases and SETUP have, each with its file,
// line, and reason.
func TestCaseErrors(t *testing.T) {
	t.Parallel()

	proc := "PROCEDURE P\nCASE B\nEND CASE\nEND PROCEDURE\n"

	cases := []struct {
		name   string
		src    string
		files  map[string]string
		file   string
		line   int
		reason string
	}{
		{"no id", "CASE\nEND CASE\n", nil, "TEST", 1, `CASE is written CASE id "title", the title optional`},
		{"title a word", "CASE A01 title\nEND CASE\n", nil, "TEST", 1, `CASE is written CASE id "title", the title optional`},
		{"bad id", "CASE A-1\nEND CASE\n", nil, "TEST", 1, `"A-1" can't be a case's id: an id is letters, digits, _, and $`},
		{"id twice", "CASE A\nEND CASE\nCASE a\nEND CASE\n", nil, "TEST", 3, "case A is already the CASE at line 1"},
		{"case in a case", "CASE A\nCASE B\nEND CASE\nEND CASE\n", nil, "TEST", 2,
			"a CASE can't be inside another (the CASE begun at line 1)"},
		{"case in a case, by a call", proc + "CASE A\nP\nEND CASE\n", nil, "TEST", 2,
			"a CASE can't be inside another (case A, begun at line 5) (in procedure P, called from line 6 of TEST)"},
		{"case in SETUP, by a call", proc + "SETUP\nP\nEND SETUP\n", nil, "TEST", 2,
			"a CASE can't be inside SETUP (in procedure P, called from line 6 of TEST)"},
		{"SETUP twice", "SETUP\nEND SETUP\nSETUP\nEND SETUP\n", nil, "TEST", 3,
			"a script has one SETUP block, and this one's is at line 1"},
		{"SETUP after a case", "CASE A\nEND CASE\nSETUP\nEND SETUP\n", nil, "TEST", 3,
			"SETUP comes before the first CASE (line 1)"},
		{"SETUP in a block", "FOR V IN a\nSETUP\nEND SETUP\nEND FOR\n", nil, "TEST", 2,
			"SETUP can't be inside a block (the FOR begun at line 1)"},
		{"SETUP in a procedure", "PROCEDURE P\nSETUP\nEND SETUP\nEND PROCEDURE\n", nil, "TEST", 2,
			"SETUP can't be inside a block (the PROCEDURE begun at line 1)"},
		{"SETUP with words", "SETUP now\nEND SETUP\n", nil, "TEST", 1, "SETUP stands alone on its line"},
		{"case in an include", "INCLUDE \"c.inc\"\n", map[string]string{"c.inc": "CASE A\nEND CASE\n"}, "c.inc", 1,
			"an included file holds only PROCEDURE blocks and INCLUDEs (included from line 1 of TEST)"},
		{"wrong END", "CASE A\nEND SETUP\n", nil, "TEST", 2,
			"END SETUP, but the block open is the CASE begun at line 1 (END CASE ends it)"},
	}

	for _, c := range cases {
		_, err := ParseWith("TEST", c.src, LoadOptions{Include: mapIncluder(c.files)})

		var se *SyntaxError
		if !errors.As(err, &se) {
			t.Errorf("%s: %v, want a SyntaxError", c.name, err)

			continue
		}

		if se.Script != c.file || se.Line != c.line || se.Reason != c.reason {
			t.Errorf("%s: %s line %d: %s\nwant %s line %d: %s", c.name, se.Script, se.Line, se.Reason, c.file, c.line, c.reason)
		}
	}
}

// casesScript has a SETUP, two cases, and a statement after them.
const casesScript = `SETUP
    TYPE "SETUP"
    WAIT "$ "
END SETUP
CASE A01 "first"
    TYPE "ONE"
    WAIT "$ "
END CASE
CASE A02
    TYPE "TWO"
    WAIT "$ "
END CASE
TYPE "BYE"
`

// TestCasesRun: SETUP runs before the first case that runs, each case is
// noted at its start and its end with its outcome, and the capture ends
// with the counts.
func TestCasesRun(t *testing.T) {
	t.Parallel()

	r := loadRun(t, newEcho(), Options{}, Selection{}, casesScript)

	wantFailures(t, r)
	wantCases(t, r, "A01 passed", "A02 passed")
	wantCapture(t, r,
		"# script TEST started",
		": $<SP>",
		"# 1 SETUP",
		`# 2 TYPE "SETUP"`,
		"| SETUP",
		": $<SP>",
		`# 3 WAIT "$ "`,
		"# 4 END SETUP",
		`# 5 CASE A01 "first"`,
		`# 6 TYPE "ONE"`,
		"| ONE",
		": $<SP>",
		`# 7 WAIT "$ "`,
		"# 8 END CASE A01 passed",
		"# 9 CASE A02",
		`# 10 TYPE "TWO"`,
		"| TWO",
		": $<SP>",
		`# 11 WAIT "$ "`,
		"# 12 END CASE A02 passed",
		`# 13 TYPE "BYE"`,
		"| BYE",
		": $<SP>",
		"# script TEST ended, 0 failures",
		"# 2 cases: 2 passed",
	)
}

// TestCasesSelected: a case not selected is noted as skipped, SETUP runs
// before the first that runs, and with none selected SETUP doesn't run at
// all; the statements outside cases run either way.
func TestCasesSelected(t *testing.T) {
	t.Parallel()

	term := newEcho()
	r := loadRun(t, term, Options{}, Selection{Cases: "a02"}, casesScript)

	wantCases(t, r, "A01 skipped", "A02 passed")
	wantCapture(t, r,
		"# script TEST started",
		": $<SP>",
		`# 5 CASE A01 "first" skipped`,
		"# 1 SETUP",
		`# 2 TYPE "SETUP"`,
		"| SETUP",
		": $<SP>",
		`# 3 WAIT "$ "`,
		"# 4 END SETUP",
		"# 9 CASE A02",
		`# 10 TYPE "TWO"`,
		"| TWO",
		": $<SP>",
		`# 11 WAIT "$ "`,
		"# 12 END CASE A02 passed",
		`# 13 TYPE "BYE"`,
		"| BYE",
		": $<SP>",
		"# script TEST ended, 0 failures",
		"# 2 cases: 1 passed, 1 skipped",
	)

	if term.typed() != "SETUP\rTWO\rBYE\r" {
		t.Errorf("typed %q", term.typed())
	}

	term = newEcho()
	r = loadRun(t, term, Options{}, Selection{Passed: []string{"A01", "A02"}}, casesScript)

	wantCases(t, r, "A01 skipped", "A02 skipped")
	wantCapture(t, r,
		"# script TEST started",
		": $<SP>",
		`# 5 CASE A01 "first" skipped`,
		"# 9 CASE A02 skipped",
		`# 13 TYPE "BYE"`,
		"| BYE",
		": $<SP>",
		"# script TEST ended, 0 failures",
		"# 2 cases: 2 skipped",
	)

	if term.typed() != "BYE\r" {
		t.Errorf("typed %q", term.typed())
	}
}

// failingScript's first case fails at its WAIT.
const failingScript = `CASE B01
    TYPE "ONE"
    WAIT "nothing" TIMEOUT 0.02
    TYPE "NOT TYPED"
END CASE
CASE B02
    TYPE "TWO"
END CASE
`

// TestCaseFailure: a failure ends its case; with no operator at a
// keyboard the script stops, and the case after it isn't run. With one,
// the keyboard is handed over, and once it is handed back the next case
// runs.
func TestCaseFailure(t *testing.T) {
	t.Parallel()

	term := newEcho()
	r := loadRun(t, term, Options{Operator: &fakeOperator{}}, Selection{}, failingScript)

	wantFailures(t, r, Failure{Line: 3, Reason: `"nothing" not seen within 0.02 seconds`})
	wantCases(t, r, "B01 failed", "B02 not run")
	wantCapture(t, r,
		"# script TEST started",
		": $<SP>",
		"# 1 CASE B01",
		`# 2 TYPE "ONE"`,
		"| ONE",
		": $<SP>",
		`# 3 WAIT "nothing" TIMEOUT 0.02`,
		`# FAILED at line 3: "nothing" not seen within 0.02 seconds`,
		"# 5 END CASE B01 failed",
		"# case B01 failed with no operator at a keyboard to put things right, so the script stops",
		"# script TEST ended, 1 failure",
		"# 2 cases: 1 failed, 1 not run",
	)

	if term.typed() != "ONE\r" {
		t.Errorf("typed %q", term.typed())
	}

	term = newEcho()
	op := &interactOperator{keys: []string{"FIX\r"}}
	r = loadRun(t, term, Options{Operator: op}, Selection{}, failingScript)

	wantCases(t, r, "B01 failed", "B02 passed")
	wantCapture(t, r,
		"# script TEST started",
		": $<SP>",
		"# 1 CASE B01",
		`# 2 TYPE "ONE"`,
		"| ONE",
		": $<SP>",
		`# 3 WAIT "nothing" TIMEOUT 0.02`,
		`# FAILED at line 3: "nothing" not seen within 0.02 seconds`,
		"# 5 END CASE B01 failed",
		"# case B01 failed: the keyboard is handed to the operator",
		"| FIX",
		": $<SP>",
		"# the operator handed the keyboard back",
		"# 6 CASE B02",
		`# 7 TYPE "TWO"`,
		"| TWO",
		": $<SP>",
		"# 8 END CASE B02 passed",
		"# script TEST ended, 1 failure",
		"# 2 cases: 1 passed, 1 failed",
	)

	if term.typed() != "ONE\rFIX\rTWO\r" || !slices.Equal(op.texts, []string{"case B01 failed - put things right for the next case"}) {
		t.Errorf("typed %q, shown %q", term.typed(), op.texts)
	}
}

// TestCaseFailureContinue: under SET FAILURE CONTINUE a failure is noted
// and its case goes on to its end, failed; the next case runs.
func TestCaseFailureContinue(t *testing.T) {
	t.Parallel()

	r := loadRun(t, newEcho(), Options{}, Selection{}, `SET FAILURE CONTINUE
CASE C01
    WAIT "nothing" TIMEOUT 0.02
    TYPE "ONE"
END CASE
CASE C02
    TYPE "TWO"
END CASE
`)

	wantCases(t, r, "C01 failed", "C02 passed")
	wantCapture(t, r,
		"# script TEST started",
		": $<SP>",
		"# 1 SET FAILURE CONTINUE",
		"# 2 CASE C01",
		`# 3 WAIT "nothing" TIMEOUT 0.02`,
		`# FAILED at line 3: "nothing" not seen within 0.02 seconds`,
		`# 4 TYPE "ONE"`,
		"| ONE",
		": $<SP>",
		"# 5 END CASE C01 failed",
		"# 6 CASE C02",
		`# 7 TYPE "TWO"`,
		"| TWO",
		": $<SP>",
		"# 8 END CASE C02 passed",
		"# script TEST ended, 1 failure",
		"# 2 cases: 1 passed, 1 failed",
	)
}

// TestSetupFailure: a failure in SETUP is a failure outside every case:
// under SET FAILURE STOP the script ends before any case runs.
func TestSetupFailure(t *testing.T) {
	t.Parallel()

	r := loadRun(t, newEcho(), Options{}, Selection{}, `SETUP
    WAIT "nothing" TIMEOUT 0.02
END SETUP
CASE D01
    TYPE "ONE"
END CASE
`)

	wantCases(t, r, "D01 not run")
	wantCapture(t, r,
		"# script TEST started",
		": $<SP>",
		"# 1 SETUP",
		`# 2 WAIT "nothing" TIMEOUT 0.02`,
		`# FAILED at line 2: "nothing" not seen within 0.02 seconds`,
		"# script TEST ended, 1 failure",
		"# 1 case: 1 not run",
	)
}

// TestCaseExitAndStop: EXIT in a case ends the case with its outcome so
// far, and the script; the operator's stop in a case fails it.
func TestCaseExitAndStop(t *testing.T) {
	t.Parallel()

	src := `CASE E01
    TYPE "ONE"
    EXIT
END CASE
CASE E02
END CASE
`

	r := loadRun(t, newEcho(), Options{}, Selection{}, src)

	wantCases(t, r, "E01 passed", "E02 not run")
	wantCapture(t, r,
		"# script TEST started",
		": $<SP>",
		"# 1 CASE E01",
		`# 2 TYPE "ONE"`,
		"| ONE",
		": $<SP>",
		"# 3 EXIT",
		"# 4 END CASE E01 passed",
		"# script TEST ended, 0 failures",
		"# 2 cases: 1 passed, 1 not run",
	)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	r = loadRun(t, newEcho(), Options{Context: ctx}, Selection{}, src)

	wantCases(t, r, "E01 failed", "E02 not run")

	if !r.Stopped {
		t.Error("not stopped")
	}
}

// TestTraceCalls: under SET TRACE CALLS a call is noted but its
// procedure's statements aren't, and a case's lines are noted as ever;
// SET TRACE STATEMENTS notes them again.
func TestTraceCalls(t *testing.T) {
	t.Parallel()

	r := loadRun(t, newEcho(), Options{}, Selection{}, `SET TRACE CALLS
PROCEDURE DCL command
    TYPE "<$command>"
    WAIT "$ "
END PROCEDURE
CASE T01
    DCL "ONE"
    DCL "TWO"
END CASE
SET TRACE STATEMENTS
DCL "THREE"
`)

	wantCapture(t, r,
		"# script TEST started",
		": $<SP>",
		"# 1 SET TRACE CALLS",
		"# 6 CASE T01",
		`# 7 DCL "ONE"`,
		"| ONE",
		": $<SP>",
		`# 8 DCL "TWO"`,
		"| TWO",
		": $<SP>",
		"# 9 END CASE T01 passed",
		"# 10 SET TRACE STATEMENTS",
		`# 11 DCL "THREE"`,
		`# 11.1 TYPE "THREE"`,
		"| THREE",
		": $<SP>",
		`# 11.2 WAIT "$ "`,
		"# script TEST ended, 0 failures",
		"# 1 case: 1 passed",
	)
}

// TestSelect: each part of a Selection narrows it; an id the script
// doesn't have, a range that runs backwards, or an empty item is an
// error.
func TestSelect(t *testing.T) {
	t.Parallel()

	sc := load(t, "CASE A01\nEND CASE\nCASE A02\nEND CASE\nCASE A03\nEND CASE\nCASE A04\nEND CASE\n", nil, "")

	chosen := func() []string {
		var out []string

		for i, c := range sc.Cases() {
			if sc.isSelected(i) {
				out = append(out, c.ID)
			}
		}

		return out
	}

	selections := []struct {
		sel  Selection
		want []string
	}{
		{Selection{}, []string{"A01", "A02", "A03", "A04"}},
		{Selection{Cases: "a02-a03"}, []string{"A02", "A03"}},
		{Selection{Cases: "A01, A03-A04"}, []string{"A01", "A03", "A04"}},
		{Selection{From: "A03"}, []string{"A03", "A04"}},
		{Selection{Passed: []string{"A02", "ZZ"}}, []string{"A01", "A03", "A04"}},
		{Selection{Cases: "A01,A03-A04", From: "A03", Passed: []string{"A04"}}, []string{"A03"}},
	}

	for _, c := range selections {
		if err := sc.Select(c.sel); err != nil {
			t.Errorf("%+v: %v", c.sel, err)

			continue
		}

		if got := chosen(); !slices.Equal(got, c.want) {
			t.Errorf("%+v: %q, want %q", c.sel, got, c.want)
		}
	}

	errs := []struct {
		sel    Selection
		reason string
	}{
		{Selection{Cases: "A01,X09"}, "case X09 is not in the script"},
		{Selection{Cases: "A03-A01"}, "the range A03-A01 runs backwards: case A01 comes before case A03 in the script"},
		{Selection{Cases: "A01,,A02"}, "a case's id is missing"},
		{Selection{From: "Z"}, "case Z is not in the script"},
	}

	for _, c := range errs {
		if err := sc.Select(c.sel); err == nil || err.Error() != c.reason {
			t.Errorf("%+v: %v, want %q", c.sel, err, c.reason)
		}
	}

	// A refused selection leaves the last one standing.
	if got := chosen(); !slices.Equal(got, []string{"A03"}) {
		t.Errorf("after the errors: %q", got)
	}
}

// TestRerun: PassedCases reads the cases a capture records as passed, so
// a second run of the same script runs only the case that failed.
func TestRerun(t *testing.T) {
	t.Parallel()

	got := PassedCases("# 8 END CASE A01 passed\r\n# 12 END CASE A02 failed\r\n" +
		"# 13.3 END CASE V1A passed\r\n# 5 CASE A03 skipped\r\n| # 9 END CASE X passed (output, not an event)\r\n")
	if !slices.Equal(got, []string{"A01", "V1A"}) {
		t.Errorf("%q", got)
	}

	src := "SET FAILURE CONTINUE\nCASE A01\n    TYPE \"ONE\"\nEND CASE\nCASE A02\n    WAIT \"nothing\" TIMEOUT 0.02\nEND CASE\n"

	first := loadRun(t, newEcho(), Options{}, Selection{}, src)
	wantCases(t, first, "A01 passed", "A02 failed")

	term := newEcho()
	second := loadRun(t, term, Options{}, Selection{Passed: PassedCases(first.Capture)}, src)
	wantCases(t, second, "A01 skipped", "A02 failed")

	if term.typed() != "" {
		t.Errorf("typed %q", term.typed())
	}
}

// TestCaseCounts: the counts name only the outcomes some case had, in a
// fixed order.
func TestCaseCounts(t *testing.T) {
	t.Parallel()

	c := func(o Outcome) CaseResult { return CaseResult{Outcome: o} }

	if got := CaseCounts(nil); got != "" {
		t.Errorf("%q", got)
	}

	if got := CaseCounts([]CaseResult{c(NotRun), c(Recovered), c(Passed), c(Skipped), c(Failed), c(Passed)}); got !=
		"6 cases: 2 passed, 1 failed, 1 recovered, 1 skipped, 1 not run" {
		t.Errorf("%q", got)
	}
}
