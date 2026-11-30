package prep

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/pli/diag"
	"github.com/tucats/govax/internal/pli/source"
)

// controlCase is lines run through the preprocessor, the program text it
// should leave, and its messages' identifiers.
type controlCase struct {
	lines          []string
	tokens, idents string
}

// checkControl runs each case and compares.
func checkControl(t *testing.T, cases []controlCase) {
	t.Helper()

	for _, c := range cases {
		tokens, _, idents := run(c.lines...)

		if tokens != c.tokens {
			t.Errorf("%q: tokens %q, want %q", c.lines, tokens, c.tokens)
		}

		if idents != c.idents {
			t.Errorf("%q: messages %s, want %s", c.lines, idents, c.idents)
		}
	}
}

// TestIf checks %IF: which branch is taken, the actions' forms, the test's
// conversion, and %ELSE belonging to the nearest %IF.
func TestIf(t *testing.T) {
	t.Parallel()

	branches := "%IF A %THEN %DO; X = 1; %END; %ELSE %DO; X = 2; %END; Y = 3;"

	checkControl(t, []controlCase{
		// The two branches, each a group of program text.
		{[]string{"%DECLARE A; %A = 1;", branches}, "X = 1 ; Y = 3 ;", ""},
		{[]string{"%DECLARE A;", branches}, "X = 2 ; Y = 3 ;", ""},
		// THEN's % and the action's may be left out; ELSE's may not, in
		// program text, where a bare ELSE is the program's.
		{[]string{"%IF 1 THEN DO; X = 1; %END;"}, "X = 1 ;", ""},
		{[]string{"%IF 1 %THEN %DO; IF X THEN Y = 1; %END; ELSE Z = 2;"}, "IF X THEN Y = 1 ; ELSE Z = 2 ;", ""},
		{[]string{"%IF 0 %THEN %DO; X = 1; %END; ELSE Z = 2;"}, "ELSE Z = 2 ;", ""},
		// The test, converted to a bit string: true if any bit is 1.
		{[]string{"%IF 2 > 1 %THEN %DO; A; %END; %ELSE %DO; B; %END;"}, "A ;", ""},
		{[]string{"%IF '' %THEN %DO; A; %END; %ELSE %DO; B; %END;"}, "B ;", ""},
		{[]string{"%IF '01' %THEN %DO; A; %END; %ELSE %DO; B; %END;"}, "A ;", ""},
		{[]string{"%IF '000'B %THEN %DO; A; %END; %ELSE %DO; B; %END;"}, "B ;", ""},
		// A test that fails takes neither branch.
		{[]string{"%IF 'AB' %THEN %DO; A; %END; %ELSE %DO; B; %END; C;"}, "C ;", "CONVERSION"},
		{[]string{"%IF 1 2 %THEN %DO; A; %END; C;"}, "C ;", "EXPECTED"},
		// Null actions.
		{[]string{"%IF 1 %THEN; %ELSE %DO; A; %END; B;"}, "B ;", ""},
		{[]string{"%IF 0 %THEN %; %ELSE %DO; A; %END; B;"}, "A ; B ;", ""},
		{[]string{"%IF 0 %THEN %DO; A; %END; %ELSE; B;"}, "B ;", ""},
		// Branches not taken are passed over whole: groups within groups,
		// %IF ... THEN DO; inside them.
		{[]string{"%IF 0 %THEN %DO; %DO; A; %END; B; %END; C;"}, "C ;", ""},
		{[]string{"%IF 0 %THEN %DO; %IF 1 THEN DO; A; %END; B; %END; C;"}, "C ;", ""},
		{[]string{"%IF 1 %THEN %DO; A; %END; %ELSE %DO; %DO; B; %END; %END; C;"}, "A ; C ;", ""},
		// An %ELSE belongs to the nearest %IF without one.
		{[]string{"%IF 1 %THEN %IF 1 %THEN %DO; A; %END; %ELSE %DO; B; %END; %ELSE %DO; C; %END; D;"}, "A ; D ;", ""},
		{[]string{"%IF 1 %THEN %IF 0 %THEN %DO; A; %END; %ELSE %DO; B; %END; %ELSE %DO; C; %END; D;"}, "B ; D ;", ""},
		{[]string{"%IF 0 %THEN %IF 1 %THEN %DO; A; %END; %ELSE %DO; B; %END; %ELSE %DO; C; %END; D;"}, "C ; D ;", ""},
		// The mistakes.
		{[]string{"%IF 1; X;"}, "X ;", "EXPECTED"},
		{[]string{"%IF 1 %THEN"}, "", "EXPECTED"},
		{[]string{"%IF 1 %THEN %END; X;"}, "X ;", "PREPACTION"},
		{[]string{"%IF 1 %THEN %L: ; X;"}, "X ;", "PREPACTION"},
		{[]string{"%ELSE %DO; X; %END; Y;"}, "Y ;", "PREPELSE"},
		{[]string{"%THEN %DO; X; %END; Y;"}, "Y ;", "PREPTHEN"},
	})

	// Actions that are preprocessor statements.
	cases := []struct {
		lines []string
		n     string
	}{
		{[]string{"%IF 1 %THEN %N = 5; %ELSE %N = 6;"}, "5"},
		{[]string{"%IF 0 %THEN %N = 5; %ELSE %N = 6;"}, "6"},
		{[]string{"%IF 1 THEN N = 5;"}, "5"},
		{[]string{"%IF 0 THEN N = 5;"}, "0"},
		{[]string{"%IF 0 %THEN %IF 1 %THEN %N = 1; %ELSE %N = 2;"}, "0"},
		{[]string{"%IF 1 %THEN %IF 0 %THEN %N = 1; %ELSE %N = 2;"}, "2"},
		{[]string{"%IF 1 %THEN %IF 0 %THEN %N = 1; %ELSE %N = 2; %ELSE %N = 3;"}, "2"},
		{[]string{"%IF 0 %THEN %IF 0 %THEN %N = 1; %ELSE %N = 2; %ELSE %N = 3;"}, "3"},
		{[]string{"%IF 0 %THEN %DECLARE Q; %ELSE %N = Q;"}, "0"},
	}

	for _, c := range cases {
		lines := append([]string{"%DECLARE N;"}, c.lines...)
		if n, _ := valueAfter(t, "N", lines...); n != c.n {
			t.Errorf("%q: N = %s, want %s", c.lines, n, c.n)
		}
	}
}

// TestPassedOver checks that text control doesn't reach isn't obeyed: no
// declaration made, no %INCLUDE read, no message for a statement's
// mistakes; but its lines are read.
func TestPassedOver(t *testing.T) {
	t.Parallel()

	if _, vars, idents := run("%IF 0 %THEN %DO; %DECLARE Q; %Q = 1 / 0; %FOO; %END;"); idents != "" || vars["Q"] != "" {
		t.Errorf("passed-over statements obeyed: %v %s", vars, idents)
	}

	fs := &files{lines: map[string][]string{}}

	out, messages := include(fs,
		"%IF 0 %THEN %INCLUDE 'GONE';",
		"%IF 0 %THEN %DO;",
		"  %INCLUDE 'GONE';",
		"%END;",
		"X = 1;")

	if len(messages) != 0 || len(fs.opened) != 0 {
		t.Errorf("an %%INCLUDE not reached was read: %v %v", messages, fs.opened)
	}

	if got := order(out.Lines); got != "MAIN.PLI:1/0 MAIN.PLI:2/0 MAIN.PLI:3/0 MAIN.PLI:4/0 MAIN.PLI:5/0" {
		t.Errorf("lines read: %s", got)
	}
}

// TestDo checks %DO groups by themselves.
func TestDo(t *testing.T) {
	t.Parallel()

	checkControl(t, []controlCase{
		{[]string{"%DO; X; %END; Y;"}, "X ; Y ;", ""},
		{[]string{"%DO; %DO; X; %END; %END; Y;"}, "X ; Y ;", ""},
		{[]string{"%DO I = 1 TO 3; X; %END;"}, "X ;", "PREPDOLOOP"},
		{[]string{"%DO WHILE (1); X; %END;"}, "X ;", "PREPDOLOOP"},
		{[]string{"%END; X;"}, "X ;", "PREPEND"},
		{[]string{"%END X; Y;"}, "Y ;", "EXPECTED,PREPEND"},
		{[]string{"%DO; X;"}, "X ;", "PREPOPEN"},
		{[]string{"%IF 0 %THEN %DO; X;"}, "", "PREPOPEN"},
		{[]string{"%DO"}, "", "EXPECTED"},
	})
}

// TestGoto checks %GOTO and labels.
func TestGoto(t *testing.T) {
	t.Parallel()

	checkControl(t, []controlCase{
		{[]string{"%GOTO L; X; %DECLARE Q; %Q = 1; %L: ; Y;"}, "Y ;", ""},
		{[]string{"%GO TO L; X; %L: ; Y;"}, "Y ;", ""},
		// Labels, more than one on a statement.
		{[]string{"%L: M: ; X;"}, "X ;", ""},
		{[]string{"%GOTO M; X; %L: M: ; Y;"}, "Y ;", ""},
		// Out of groups, and past an %ELSE.
		{[]string{"%DO; %GOTO L; X; %END; Y; %L: ; Z;"}, "Z ;", ""},
		{[]string{"%IF 1 %THEN %DO; %GOTO L; %END; %ELSE %DO; X; %END; Y; %L: ; Z;"}, "Z ;", ""},
		{[]string{"%IF 1 %THEN %GOTO L; %ELSE %DO; X; %END; Y; %L: ; Z;"}, "Z ;", ""},
		// Past a group, its label not in it.
		{[]string{"%GOTO L; %DO; X; %END; %L: ; Y;"}, "Y ;", ""},
		// Within the group it's in.
		{[]string{"%DO; %GOTO L; X; %L: ; Y; %END; Z;"}, "Y ; Z ;", ""},
		// The mistakes.
		{[]string{"%L: ; X; %GOTO L; Y;"}, "X ;", "PREPGOTO"},
		{[]string{"%GOTO L; X;"}, "", "PREPGOTO"},
		{[]string{"%GOTO L; %DO; %L: ; X; %END; Y;"}, "", "PREPGOTO"},
		{[]string{"%GOTO; X;"}, "X ;", "EXPECTED"},
		{[]string{"%GOTO L M; X;"}, "X ;", "EXPECTED"},
		{[]string{"%GO L; X;"}, "X ;", "PREPSTMT"},
	})

	// The statement after the label is obeyed.
	if n, idents := valueAfter(t, "N", "%DECLARE N; %GOTO L; %N = 1; %L: N = 2;"); n != "2" || idents != "" {
		t.Errorf("after the label: N = %s, messages %s", n, idents)
	}
}

// TestControlMessagesPoint checks where the control statements' messages
// point.
func TestControlMessagesPoint(t *testing.T) {
	t.Parallel()

	var messages diag.List

	Process([]*source.File{{Spec: "T.PLI", Lines: []string{"X;", "%GOTO NOWHERE;", "%DO;"}}}, Options{}, &messages)

	var got []string
	for _, m := range messages.Messages() {
		got = append(got, m.String())
	}

	want := []string{
		"%PLIG-E-PREPOPEN, this %DO group has no %END before the end of the program\n" +
			"  at line 3 of T.PLI\n  %DO;\n   ^",
		"%PLIG-E-PREPGOTO, %GOTO can't reach NOWHERE: no preprocessor label of that name follows it\n" +
			"  at line 2 of T.PLI\n  %GOTO NOWHERE;\n        ^",
	}

	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("messages:\n%s", strings.Join(got, "\n"))
	}
}
