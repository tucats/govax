package termscript

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
)

// The tests of the run-time control flow (flow.go, the phase doc's
// Decisions 8 and 9). Each expected listing and capture was worked out by
// hand from the decisions, the capture's rules, and the fakes' replies
// before the first run.

// wantLoadErrors loads each source and checks the SyntaxError's file,
// line, and reason.
func wantLoadErrors(t *testing.T, cases []loadErrorCase) {
	t.Helper()

	for _, c := range cases {
		_, err := ParseWith("TEST", c.src, LoadOptions{Include: mapIncluder(nil)})

		var se *SyntaxError
		if !errors.As(err, &se) {
			t.Errorf("%s: %v, want a SyntaxError", c.name, err)

			continue
		}

		if se.Script != "TEST" || se.Line != c.line || se.Reason != c.reason {
			t.Errorf("%s: %s line %d: %s\nwant TEST line %d: %s", c.name, se.Script, se.Line, se.Reason, c.line, c.reason)
		}
	}
}

type loadErrorCase struct {
	name   string
	src    string
	line   int
	reason string
}

// TestExpandElse: a wait with ELSE is noted with its whole line and
// followed by the ELSE's statements: a statement, a call and its
// procedure's statements, or another wait with its own ELSE. An ELSE in a
// string is text.
func TestExpandElse(t *testing.T) {
	t.Parallel()

	sc := load(t, `PROCEDURE FIX
    KEY CTRL/Y
    TYPE "X"
END PROCEDURE
WAIT "$ " TIMEOUT 15 ELSE KEY CTRL/Z   ! a comment
WAIT INPUT else FIX
WAIT "a" ELSE WAIT "b" ELSE TYPE "c"
TYPE "else ELSE x"
`, nil, "")

	wantListing(t, sc,
		`5 WAIT "$ " TIMEOUT 15 ELSE KEY CTRL/Z`,
		"5 KEY CTRL/Z",
		"6 WAIT INPUT else FIX",
		"6 FIX",
		"6.1 KEY CTRL/Y",
		`6.2 TYPE "X"`,
		`7 WAIT "a" ELSE WAIT "b" ELSE TYPE "c"`,
		`7 WAIT "b" ELSE TYPE "c"`,
		`7 TYPE "c"`,
		`8 TYPE "else ELSE x"`,
	)

	// Each wait's ELSE is the statements after it, up to the index given.
	want := map[int][2]int{0: {1, 2}, 2: {3, 6}, 6: {7, 9}, 7: {8, 9}}

	for i, st := range sc.Statements {
		r, ok := want[i]

		switch {
		case ok && (st.orElse == nil || st.orElse.begin != r[0] || st.orElse.end != r[1]):
			t.Errorf("statement %d: ELSE %+v, want %v", i, st.orElse, r)
		case !ok && st.orElse != nil:
			t.Errorf("statement %d: ELSE %+v, want none", i, st.orElse)
		}
	}

	wantLoadErrors(t, []loadErrorCase{
		{"after TYPE", `TYPE "x" ELSE KEY A`, 1, "ELSE follows only a WAIT, which may not be met"},
		{"after EXPECT", `EXPECT "x" ELSE KEY A`, 1, "ELSE follows only a WAIT, which may not be met"},
		{"nothing after", `WAIT "x" ELSE`, 1, "ELSE needs a statement after it"},
		{"a block after", `WAIT "x" ELSE FOR V IN a`, 1, "ELSE is followed by one statement or a procedure's call, not FOR"},
		{"not a statement", `WAIT "x" ELSE WAITT`, 1, `"WAITT" is not a statement`},
		{"a bad wait", `WAIT ELSE KEY A`, 1, "WAIT needs a string in quotes"},
	})
}

// TestElseRun: a wait that is met passes over its ELSE; one that isn't is
// noted as not met, its ELSE runs, and it isn't a failure. A failure in
// the ELSE is one.
func TestElseRun(t *testing.T) {
	t.Parallel()

	term := newEcho()
	r := loadRun(t, term, Options{}, Selection{}, `TYPE "ONE"
WAIT "$ " ELSE TYPE "NOT TYPED"
WAIT "nothing" TIMEOUT 0.02 ELSE TYPE "FIX"
WAIT "$ "
`)

	wantFailures(t, r)
	wantCapture(t, r,
		"# script TEST started",
		": $<SP>",
		`# 1 TYPE "ONE"`,
		"| ONE",
		": $<SP>",
		`# 2 WAIT "$ " ELSE TYPE "NOT TYPED"`,
		`# 3 WAIT "nothing" TIMEOUT 0.02 ELSE TYPE "FIX"`,
		`# not met at line 3: "nothing" not seen within 0.02 seconds, so its ELSE runs`,
		`# 3 TYPE "FIX"`,
		"| FIX",
		": $<SP>",
		`# 4 WAIT "$ "`,
		"# script TEST ended, 0 failures",
	)

	if term.typed() != "ONE\rFIX\r" {
		t.Errorf("typed %q", term.typed())
	}

	r = loadRun(t, newEcho(), Options{}, Selection{}, `CASE A
    WAIT "nothing" TIMEOUT 0.02 ELSE WAIT "nor this" TIMEOUT 0.02
END CASE
`)

	wantFailures(t, r, Failure{Line: 2, Reason: `"nor this" not seen within 0.02 seconds`})
	wantCases(t, r, "A failed")
}

// raceScript is A.6, 5's race: DCL's prompt or "Output off" may come
// first.
const raceScript = `TYPE "SHOW"
WAIT FIRST TIMEOUT 5
    WHEN "$ "
        NOTE "prompt first"
    WHEN "Output off"
        NOTE "output off first"
        WAIT "$ "
END WAIT
TYPE "BYE"
`

// TestWaitFirstRace plays the race both ways: the arm whose text comes
// first runs, its WHEN noted, and the other doesn't.
func TestWaitFirstRace(t *testing.T) {
	t.Parallel()

	sc := load(t, raceScript, nil, "")
	wantListing(t, sc,
		`1 TYPE "SHOW"`,
		"2 WAIT FIRST TIMEOUT 5",
		`3 WHEN "$ "`,
		`4 NOTE "prompt first"`,
		`5 WHEN "Output off"`,
		`6 NOTE "output off first"`,
		`7 WAIT "$ "`,
		"8 END WAIT",
		`9 TYPE "BYE"`,
	)

	term := newFake("$ ", true, cue{on: "SHOW\r", send: "SHOW\r\nOutput off\r\n$ ", waiting: true})
	r := loadRun(t, term, Options{}, Selection{}, raceScript)

	wantFailures(t, r)
	wantCapture(t, r,
		"# script TEST started",
		": $<SP>",
		`# 1 TYPE "SHOW"`,
		"| SHOW",
		": Output off",
		"# 2 WAIT FIRST TIMEOUT 5",
		"|",
		": $<SP>",
		`# 5 WHEN "Output off"`,
		`# 6 NOTE "output off first"`,
		`# 7 WAIT "$ "`,
		`# 9 TYPE "BYE"`,
		"# script TEST ended, 0 failures",
	)

	term = newFake("$ ", true, cue{on: "SHOW\r", send: "SHOW\r\n$ ", waiting: true})
	r = loadRun(t, term, Options{}, Selection{}, raceScript)

	wantFailures(t, r)
	wantCapture(t, r,
		"# script TEST started",
		": $<SP>",
		`# 1 TYPE "SHOW"`,
		"| SHOW",
		": $<SP>",
		"# 2 WAIT FIRST TIMEOUT 5",
		`# 3 WHEN "$ "`,
		`# 4 NOTE "prompt first"`,
		`# 9 TYPE "BYE"`,
		"# script TEST ended, 0 failures",
	)

	if term.typed() != "SHOW\rBYE\r" {
		t.Errorf("typed %q", term.typed())
	}
}

// TestWaitFirstTimeout: with none of the texts seen, WHEN TIMEOUT runs,
// and it isn't a failure; with no WHEN TIMEOUT, it is. Under SET FAILURE
// CONTINUE no arm runs, and the script goes on after END WAIT.
func TestWaitFirstTimeout(t *testing.T) {
	t.Parallel()

	r := loadRun(t, newEcho(), Options{}, Selection{}, `WAIT FIRST TIMEOUT 0.02
    WHEN "a"
    WHEN "b"
    WHEN TIMEOUT
        TYPE "LATE"
END WAIT
`)

	wantFailures(t, r)
	wantCapture(t, r,
		"# script TEST started",
		": $<SP>",
		"# 1 WAIT FIRST TIMEOUT 0.02",
		`# not met at line 1: "a" or "b" not seen within 0.02 seconds, so WHEN TIMEOUT runs`,
		"# 4 WHEN TIMEOUT",
		`# 5 TYPE "LATE"`,
		"| LATE",
		": $<SP>",
		"# script TEST ended, 0 failures",
	)

	term := newEcho()
	r = loadRun(t, term, Options{}, Selection{}, `SET FAILURE CONTINUE
WAIT FIRST TIMEOUT 0.02
    WHEN "a"
        TYPE "A"
END WAIT
TYPE "AFTER"
`)

	wantFailures(t, r, Failure{Line: 2, Reason: `"a" not seen within 0.02 seconds`})

	if term.typed() != "AFTER\r" {
		t.Errorf("typed %q", term.typed())
	}
}

// recoverScript's first case fails, and RECOVER brings the session back.
const recoverScript = `RECOVER
    TYPE "FIX"
    WAIT "$ "
END RECOVER
CASE B01
    TYPE "ONE"
    WAIT "nothing" TIMEOUT 0.02
END CASE
CASE B02
    TYPE "TWO"
END CASE
`

// failedRecoveryScript's RECOVER fails too.
const failedRecoveryScript = `RECOVER
    TYPE "FIX"
    WAIT "fixed" TIMEOUT 0.02
    TYPE "NOT TYPED"
END RECOVER
CASE B01
    WAIT "nothing" TIMEOUT 0.02
END CASE
CASE B02
    TYPE "TWO"
END CASE
`

// TestRecover: after a case fails, RECOVER runs before its END is noted;
// if it works, the case is recovered and the next runs. If it fails, the
// keyboard is handed to the operator, or, with no one at it, the script
// stops.
func TestRecover(t *testing.T) {
	t.Parallel()

	term := newEcho()
	r := loadRun(t, term, Options{}, Selection{}, recoverScript)

	wantFailures(t, r, Failure{Line: 7, Reason: `"nothing" not seen within 0.02 seconds`})
	wantCases(t, r, "B01 recovered", "B02 passed")
	wantCapture(t, r,
		"# script TEST started",
		": $<SP>",
		"# 5 CASE B01",
		`# 6 TYPE "ONE"`,
		"| ONE",
		": $<SP>",
		`# 7 WAIT "nothing" TIMEOUT 0.02`,
		`# FAILED at line 7: "nothing" not seen within 0.02 seconds`,
		"# 1 RECOVER",
		`# 2 TYPE "FIX"`,
		"| FIX",
		": $<SP>",
		`# 3 WAIT "$ "`,
		"# 4 END RECOVER",
		"# 8 END CASE B01 recovered",
		"# 9 CASE B02",
		`# 10 TYPE "TWO"`,
		"| TWO",
		": $<SP>",
		"# 11 END CASE B02 passed",
		"# script TEST ended, 1 failure",
		"# 2 cases: 1 passed, 1 recovered",
	)

	if term.typed() != "ONE\rFIX\rTWO\r" {
		t.Errorf("typed %q", term.typed())
	}

	// A recovered case didn't pass, so --rerun runs it again.
	if got := PassedCases(r.Capture); !slices.Equal(got, []string{"B02"}) {
		t.Errorf("passed %q", got)
	}

	r = loadRun(t, newEcho(), Options{Operator: &fakeOperator{}}, Selection{}, failedRecoveryScript)

	wantCases(t, r, "B01 failed", "B02 not run")
	wantCapture(t, r,
		"# script TEST started",
		": $<SP>",
		"# 6 CASE B01",
		`# 7 WAIT "nothing" TIMEOUT 0.02`,
		`# FAILED at line 7: "nothing" not seen within 0.02 seconds`,
		"# 1 RECOVER",
		`# 2 TYPE "FIX"`,
		"| FIX",
		": $<SP>",
		`# 3 WAIT "fixed" TIMEOUT 0.02`,
		`# FAILED at line 3: "fixed" not seen within 0.02 seconds`,
		"# 8 END CASE B01 failed",
		"# case B01 failed, and so did the recovery, with no operator at a keyboard to put things right, so the script stops",
		"# script TEST ended, 2 failures",
		"# 2 cases: 1 failed, 1 not run",
	)

	term = newEcho()
	op := &interactOperator{keys: []string{"OK\r"}}
	r = loadRun(t, term, Options{Operator: op}, Selection{}, failedRecoveryScript)

	wantCases(t, r, "B01 failed", "B02 passed")
	wantCapture(t, r,
		"# script TEST started",
		": $<SP>",
		"# 6 CASE B01",
		`# 7 WAIT "nothing" TIMEOUT 0.02`,
		`# FAILED at line 7: "nothing" not seen within 0.02 seconds`,
		"# 1 RECOVER",
		`# 2 TYPE "FIX"`,
		"| FIX",
		": $<SP>",
		`# 3 WAIT "fixed" TIMEOUT 0.02`,
		`# FAILED at line 3: "fixed" not seen within 0.02 seconds`,
		"# 8 END CASE B01 failed",
		"# case B01 failed, and so did the recovery: the keyboard is handed to the operator",
		"| OK",
		": $<SP>",
		"# the operator handed the keyboard back",
		"# 9 CASE B02",
		`# 10 TYPE "TWO"`,
		"| TWO",
		": $<SP>",
		"# 11 END CASE B02 passed",
		"# script TEST ended, 2 failures",
		"# 2 cases: 1 passed, 1 failed",
	)

	if term.typed() != "FIX\rOK\rTWO\r" ||
		!slices.Equal(op.texts, []string{"case B01 failed, and so did the recovery - put things right for the next case"}) {
		t.Errorf("typed %q, shown %q", term.typed(), op.texts)
	}
}

// TestFlowBlockErrors: the errors WAIT FIRST, WHEN, and RECOVER have,
// each with its line and reason.
func TestFlowBlockErrors(t *testing.T) {
	t.Parallel()

	proc := "PROCEDURE P\nCASE B\nEND CASE\nEND PROCEDURE\n"

	wantLoadErrors(t, []loadErrorCase{
		{"no WHEN first", "WAIT FIRST\nTYPE \"x\"\nWHEN \"a\"\nEND WAIT\n", 2, "the WAIT FIRST begun at line 1 starts with a WHEN"},
		{"WHEN alone", "WHEN \"a\"\n", 1, "WHEN is only in a WAIT FIRST block"},
		{"WHEN in a FOR", "WAIT FIRST\nWHEN \"a\"\nFOR V IN x\nWHEN \"b\"\nEND FOR\nEND WAIT\n", 4,
			"WHEN is only in a WAIT FIRST block"},
		{"no WHEN", "WAIT FIRST\nEND WAIT\n", 1, "the WAIT FIRST block has no WHEN"},
		{"only TIMEOUT", "WAIT FIRST\nWHEN TIMEOUT\nEND WAIT\n", 1, `the WAIT FIRST needs a WHEN "text" to wait for`},
		{"TIMEOUT twice", "WAIT FIRST\nWHEN \"a\"\nWHEN TIMEOUT\nWHEN TIMEOUT\nEND WAIT\n", 4,
			"this WAIT FIRST has a WHEN TIMEOUT already"},
		{"text twice", "WAIT FIRST\nWHEN \"a\"\nWHEN \"a\"\nEND WAIT\n", 3,
			`this WAIT FIRST waits for "a" already, in an arm before this one`},
		{"WHEN a word", "WAIT FIRST\nWHEN a\nEND WAIT\n", 2, `WHEN is written WHEN "text" or WHEN TIMEOUT`},
		{"WHEN nothing", "WAIT FIRST\nWHEN \"\"\nEND WAIT\n", 2, "WHEN needs some text to wait for"},
		{"header", "WAIT FIRST NOW\nWHEN \"a\"\nEND WAIT\n", 1, "WAIT FIRST takes only TIMEOUT and a number of seconds"},
		{"CASE in WAIT FIRST", "WAIT FIRST\nWHEN \"a\"\nCASE A\nEND CASE\nEND WAIT\n", 3,
			"a CASE can't be inside a WAIT FIRST (the one begun at line 1)"},
		{"CASE in WAIT FIRST, by a call", proc + "WAIT FIRST\nWHEN \"a\"\nP\nEND WAIT\n", 2,
			"a CASE can't be inside a WAIT FIRST (in procedure P, called from line 7 of TEST)"},
		{"CASE in RECOVER, by a call", proc + "RECOVER\nP\nEND RECOVER\n", 2,
			"a CASE can't be inside RECOVER (in procedure P, called from line 6 of TEST)"},
		{"END WAIT alone", "END WAIT\n", 1, "END WAIT, but no WAIT block is open"},
		{"RECOVER twice", "RECOVER\nEND RECOVER\nRECOVER\nEND RECOVER\n", 3,
			"a script has one RECOVER block, and this one's is at line 1"},
		{"RECOVER after a case", "CASE A\nEND CASE\nRECOVER\nEND RECOVER\n", 3, "RECOVER comes before the first CASE (line 1)"},
		{"RECOVER in a block", "FOR V IN a\nRECOVER\nEND RECOVER\nEND FOR\n", 2,
			"RECOVER can't be inside a block (the FOR begun at line 1)"},
		{"RECOVER with words", "RECOVER now\nEND RECOVER\n", 1, "RECOVER stands alone on its line"},
		{"procedure WHEN", "PROCEDURE WHEN\nEND PROCEDURE\n", 1, "WHEN can't name a procedure: it is a statement's keyword"},
	})
}

// TestWatchFail: a watched text that comes during a wait ends it at once,
// as a failure of the WATCH noted where the text ended; FAIL ends the
// case, and RECOVER runs.
func TestWatchFail(t *testing.T) {
	t.Parallel()

	term := newFake("$ ", true,
		cue{on: "GO\r", send: "GO\r\nFATAL BUG CHECK\r\n", delay: 30 * time.Millisecond},
		cue{on: "FIX\r", send: "FIX\r\n$ ", waiting: true})

	start := time.Now()
	r := loadRun(t, term, Options{}, Selection{}, `RECOVER
    TYPE "FIX"
    WAIT "$ "
END RECOVER
WATCH "BUG CHECK" FAIL
CASE W01
    TYPE "GO"
    WAIT "done" TIMEOUT 10
END CASE
`)

	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("the wait went on for %v", d)
	}

	wantFailures(t, r, Failure{Line: 5, Reason: `the watched text "BUG CHECK" was seen`})
	wantCases(t, r, "W01 recovered")
	wantCapture(t, r,
		"# script TEST started",
		": $<SP>",
		`# 5 WATCH "BUG CHECK" FAIL`,
		"# 6 CASE W01",
		`# 7 TYPE "GO"`,
		"| GO",
		": FATAL BUG CHECK",
		`# 8 WAIT "done" TIMEOUT 10`,
		`# FAILED at line 5: the watched text "BUG CHECK" was seen`,
		"|",
		"# 1 RECOVER",
		`# 2 TYPE "FIX"`,
		"| FIX",
		": $<SP>",
		`# 3 WAIT "$ "`,
		"# 4 END RECOVER",
		"# 9 END CASE W01 recovered",
		"# script TEST ended, 1 failure",
		"# 1 case: 1 recovered",
	)

	// FAIL ends the case at once even under SET FAILURE CONTINUE.
	term = newFake("$ ", true, cue{on: "GO\r", send: "GO\r\nFATAL BUG CHECK\r\n", delay: 30 * time.Millisecond})
	r = loadRun(t, term, Options{}, Selection{}, `SET FAILURE CONTINUE
WATCH "BUG CHECK" FAIL
CASE W01
    TYPE "GO"
    WAIT "done" TIMEOUT 10
    TYPE "AFTER"
END CASE
`)

	wantCases(t, r, "W01 failed")

	if term.typed() != "GO\r" {
		t.Errorf("typed %q", term.typed())
	}
}

// TestWatchStop: STOP ends the script, with the keyboard handed to the
// operator first when there is one. The fake answers TYPE at once, so the
// text is found by the check after TYPE, and the WAIT never begins.
func TestWatchStop(t *testing.T) {
	t.Parallel()

	src := `WATCH "sim>" STOP
TYPE "ONE"
WAIT "$ "
TYPE "TWO"
`

	term := newFake("$ ", true, cue{on: "ONE\r", send: "ONE\r\nsim>"})
	r := loadRun(t, term, Options{}, Selection{}, src)

	wantFailures(t, r, Failure{Line: 1, Reason: `the watched text "sim>" was seen`})
	wantCapture(t, r,
		"# script TEST started",
		": $<SP>",
		`# 1 WATCH "sim>" STOP`,
		`# 2 TYPE "ONE"`,
		"| ONE",
		": sim>",
		`# FAILED at line 1: the watched text "sim>" was seen`,
		"# the script stops, as the WATCH at line 1 says",
		"# script TEST ended, 1 failure",
	)

	if term.typed() != "ONE\r" {
		t.Errorf("typed %q", term.typed())
	}

	term = newFake("$ ", true, cue{on: "ONE\r", send: "ONE\r\nsim>"})
	op := &interactOperator{keys: []string{"X\r"}}
	r = loadRun(t, term, Options{Operator: op}, Selection{}, src)

	wantCapture(t, r,
		"# script TEST started",
		": $<SP>",
		`# 1 WATCH "sim>" STOP`,
		`# 2 TYPE "ONE"`,
		"| ONE",
		": sim>",
		`# FAILED at line 1: the watched text "sim>" was seen`,
		"# the keyboard is handed to the operator before the script stops",
		"# the operator handed the keyboard back",
		"# the script stops, as the WATCH at line 1 says",
		"# script TEST ended, 1 failure",
	)

	if term.typed() != "ONE\rX\r" ||
		!slices.Equal(op.texts, []string{`the watched text "sim>" was seen - the script stops once you hand the keyboard back`}) {
		t.Errorf("typed %q, shown %q", term.typed(), op.texts)
	}
}

// TestWatchOutsideCase: outside a case a watch's FAIL follows SET
// FAILURE: under CONTINUE the script goes on. A SLEEP is cut short by it.
// Under STOP, a watched text that a statement's own output holds is found
// after the statement, and the script ends.
func TestWatchOutsideCase(t *testing.T) {
	t.Parallel()

	term := newFake("", true, cue{on: "ONE\r", send: "oops\r\n", delay: 10 * time.Millisecond})
	r := loadRun(t, term, Options{}, Selection{}, `SET FAILURE CONTINUE
WATCH "oops" FAIL
TYPE "ONE"
SLEEP 5
TYPE "TWO"
`)

	wantFailures(t, r, Failure{Line: 2, Reason: `the watched text "oops" was seen`})
	wantCapture(t, r,
		"# script TEST started",
		"# 1 SET FAILURE CONTINUE",
		`# 2 WATCH "oops" FAIL`,
		`# 3 TYPE "ONE"`,
		"# 4 SLEEP 5",
		": oops",
		`# FAILED at line 2: the watched text "oops" was seen`,
		"|",
		`# 5 TYPE "TWO"`,
		"# script TEST ended, 1 failure",
	)

	term2 := newEcho()
	r = loadRun(t, term2, Options{}, Selection{}, "WATCH \"BAD\" FAIL\nTYPE \"BAD\"\nTYPE \"NEVER\"\n")

	wantFailures(t, r, Failure{Line: 1, Reason: `the watched text "BAD" was seen`})

	if term2.typed() != "BAD\r" {
		t.Errorf("typed %q", term2.typed())
	}
}

// TestWaitMatchInto: INTO keeps a match under a name: <$name> is its
// first group, or the whole match when it has none, and <$name.n> its nth;
// <$1> to <$9> are set as ever. A name that hasn't been set, or a group
// the match hasn't, is a failure at the run.
func TestWaitMatchInto(t *testing.T) {
	t.Parallel()

	term := newEcho()
	r := loadRun(t, term, Options{}, Selection{}, `TYPE "V7.3"
WAIT MATCH "V(\d+)\.(\d+)" INTO ver
TYPE "<$ver>-<$ver.2>-<$1>"
WAIT MATCH "\$ " INTO prompt
TYPE "[<$prompt>]"
`)

	wantFailures(t, r)

	if term.typed() != "V7.3\r7-3-7\r[$ ]\r" {
		t.Errorf("typed %q", term.typed())
	}

	r = loadRun(t, newEcho(), Options{}, Selection{}, `SET FAILURE CONTINUE
WAIT MATCH "nothing" TIMEOUT 0.02 INTO n ELSE NOTE "none"
TYPE "<$n>"
TYPE "V"
WAIT MATCH "(V)" INTO v
TYPE "<$v.3>"
`)

	wantFailures(t, r,
		Failure{Line: 3, Reason: "<$N> has no value: the WAIT MATCH whose INTO names it has not been met"},
		Failure{Line: 6, Reason: "<$V.3> has no value: the expression INTO V kept has 1 group"})

	wantLoadErrors(t, []loadErrorCase{
		{"before INTO", "TYPE \"<$ver>\"\nWAIT MATCH \"x\" INTO ver\n", 1,
			"<$VER> is not a parameter, a FOR variable, or an earlier WAIT MATCH's INTO name here"},
		{"a parameter's group", "PROCEDURE P x\nTYPE \"<$x.2>\"\nEND PROCEDURE\nP a\n", 2,
			"<$X.2> has no groups: X is a parameter or a FOR variable, not a WAIT MATCH's INTO name " +
				"(in procedure P, called from line 4 of TEST)"},
		{"INTO a FOR's name", "FOR v IN a\nWAIT MATCH \"x\" INTO v\nEND FOR\n", 2,
			"<$V> is already a parameter or a FOR variable here: INTO needs another name"},
		{"INTO a bad name", `WAIT MATCH "x" INTO 9x`, 1, `INTO needs a name, letters, digits, _, and $, not "9x"`},
		{"INTO twice", `WAIT MATCH "x" INTO a INTO b`, 1, "INTO is given twice"},
		{"INTO on WAIT", `WAIT "x" INTO a`, 1, `WAIT does not take "INTO"`},
		{"WATCH, no action", `WATCH "x"`, 1, "WATCH needs FAIL or STOP"},
		{"WATCH, a bad action", `WATCH "x" HALT`, 1, `WATCH needs FAIL or STOP, not "HALT"`},
		{"WATCH nothing", `WATCH "" FAIL`, 1, "WATCH needs some text to watch for"},
	})
}

// TestWatchStoppedByOperator: the operator's stop during a wait under a
// watch is a stop, not the watch's failure.
func TestWatchStoppedByOperator(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(20*time.Millisecond, cancel)

	r := loadRun(t, newEcho(), Options{Context: ctx}, Selection{}, "WATCH \"x\" STOP\nWAIT \"nothing\" TIMEOUT 5\n")

	if !r.Stopped || len(r.Failures) != 1 || r.Failures[0].Reason != "stopped by the operator" {
		t.Errorf("stopped %v, failures %v", r.Stopped, r.Failures)
	}
}
