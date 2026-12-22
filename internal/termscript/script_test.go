package termscript

import (
	"errors"
	"slices"
	"testing"
)

// TestParseStatements checks that every statement of Decision 2's table
// parses, with its arguments and qualifiers, case-blind, around comments
// and blank lines.
func TestParseStatements(t *testing.T) {
	t.Parallel()

	src := `! A script with every statement.

SEND "Y<CR>"            ! a comment after a statement
type "SHOW TIME"
KEY PF1 kp7 DOWN*5 ctrl/z
WAIT "$ " TIMEOUT 2.5
WAIT MATCH "request (\d+)"
WAIT SCREEN "[EOB]" ROW 2 TIMEOUT 5
WAIT SCREEN "x" TIMEOUT 1 ROW 3
WAIT INPUT
WAIT INPUT TIMEOUT 60
WAIT QUIET 0.5
WAIT END TIMEOUT 10
EXPECT SCREEN "Buffer" ROW 24
EXPECT SCREEN "Buffer"
EXPECT CURSOR 3 1
EXPECT "Total of 2 files."
SCREEN
SAY "say ""hello"" ! not a comment"
NOTE "a note"
PAUSE "look at the screen"
SLEEP 1
CAPTURE OFF
CAPTURE ON
SET TIMEOUT 45
SET KEYDELAY 20
SET SIZE 132 50
SET FAILURE CONTINUE
SET FAILURE STOP
HANGUP
EXIT
`

	sc, err := Parse("ALL", src)
	if err != nil {
		t.Fatal(err)
	}

	type want struct {
		line    int
		words   string
		text    string
		strings []string
		numbers []float64
		quals   map[string]float64
	}

	wants := []want{
		{3, "SEND", `SEND "Y<CR>"`, []string{"Y<CR>"}, nil, nil},
		{4, "TYPE", `type "SHOW TIME"`, []string{"SHOW TIME"}, nil, nil},
		{5, "KEY", "KEY PF1 kp7 DOWN*5 ctrl/z", nil, nil, nil},
		{6, "WAIT", `WAIT "$ " TIMEOUT 2.5`, []string{"$ "}, nil, map[string]float64{"TIMEOUT": 2.5}},
		{7, "WAIT MATCH", "", []string{`request (\d+)`}, nil, nil},
		{8, "WAIT SCREEN", "", []string{"[EOB]"}, nil, map[string]float64{"ROW": 2, "TIMEOUT": 5}},
		{9, "WAIT SCREEN", "", []string{"x"}, nil, map[string]float64{"ROW": 3, "TIMEOUT": 1}},
		{10, "WAIT INPUT", "", nil, nil, nil},
		{11, "WAIT INPUT", "", nil, nil, map[string]float64{"TIMEOUT": 60}},
		{12, "WAIT QUIET", "", nil, []float64{0.5}, nil},
		{13, "WAIT END", "", nil, nil, map[string]float64{"TIMEOUT": 10}},
		{14, "EXPECT SCREEN", "", []string{"Buffer"}, nil, map[string]float64{"ROW": 24}},
		{15, "EXPECT SCREEN", "", []string{"Buffer"}, nil, nil},
		{16, "EXPECT CURSOR", "", nil, []float64{3, 1}, nil},
		{17, "EXPECT", "", []string{"Total of 2 files."}, nil, nil},
		{18, "SCREEN", "", nil, nil, nil},
		{19, "SAY", `SAY "say ""hello"" ! not a comment"`, []string{`say "hello" ! not a comment`}, nil, nil},
		{20, "NOTE", "", []string{"a note"}, nil, nil},
		{21, "PAUSE", "", []string{"look at the screen"}, nil, nil},
		{22, "SLEEP", "", nil, []float64{1}, nil},
		{23, "CAPTURE OFF", "", nil, nil, nil},
		{24, "CAPTURE ON", "", nil, nil, nil},
		{25, "SET TIMEOUT", "", nil, []float64{45}, nil},
		{26, "SET KEYDELAY", "", nil, []float64{20}, nil},
		{27, "SET SIZE", "", nil, []float64{132, 50}, nil},
		{28, "SET FAILURE CONTINUE", "", nil, nil, nil},
		{29, "SET FAILURE STOP", "", nil, nil, nil},
		{30, "HANGUP", "", nil, nil, nil},
		{31, "EXIT", "", nil, nil, nil},
	}

	if len(sc.Statements) != len(wants) {
		t.Fatalf("%d statements, want %d", len(sc.Statements), len(wants))
	}

	for i, w := range wants {
		st := sc.Statements[i]

		if st.Line != w.line || joinWords(st) != w.words {
			t.Errorf("statement %d: line %d %q, want line %d %q", i, st.Line, joinWords(st), w.line, w.words)
		}

		if w.text != "" && st.Text != w.text {
			t.Errorf("line %d: text %q, want %q", w.line, st.Text, w.text)
		}

		if !slices.Equal(st.Strings, w.strings) || !slices.Equal(st.Numbers, w.numbers) {
			t.Errorf("line %d: %q %v", w.line, st.Strings, st.Numbers)
		}

		if len(st.Quals) != len(w.quals) {
			t.Errorf("line %d: qualifiers %v, want %v", w.line, st.Quals, w.quals)
		}

		for k, v := range w.quals {
			if st.Quals[k] != v {
				t.Errorf("line %d: %s %v, want %v", w.line, k, st.Quals[k], v)
			}
		}
	}

	keys := sc.Statements[2].Keys
	wantKeys := []KeyPress{{"PF1", 1}, {"KP7", 1}, {"DOWN", 5}, {"CTRL/Z", 1}}

	if !slices.Equal(keys, wantKeys) {
		t.Errorf("KEY: %v", keys)
	}
}

func joinWords(st *Statement) string {
	out := ""

	for i, w := range st.def.words {
		if i > 0 {
			out += " "
		}

		out += w
	}

	return out
}

// TestParseErrors checks each kind of syntax error: its line, and the
// reason given as SCRIPTSYNTAX's REASON line.
func TestParseErrors(t *testing.T) {
	t.Parallel()

	cases := []struct{ src, reason string }{
		{`WAITT "x"`, `"WAITT" is not a statement`},
		{`"x"`, "a statement must start with a keyword"},
		{`SEND "abc`, "a string has no closing quote"},
		{`SEND "a"b`, "a string must be followed by a space"},
		{`SEND a"b"`, "a quote must start a string, not stand in a word"},
		{`SEND`, "SEND needs a string in quotes"},
		{`SEND abc`, `SEND needs a string in quotes, not "abc"`},
		{`SEND "<FOO>"`, "<FOO> is not a name the notation knows"},
		{`SEND "a<b"`, "a < with no closing >, write <LT> for a less-than sign"},
		{`SEND "x" "y"`, "SEND does not take a string here"},
		{`WAIT "x" TIMEOUT`, "TIMEOUT needs a number"},
		{`WAIT "x" TIMEOUT abc`, `TIMEOUT needs a number, not "abc"`},
		{`WAIT "x" TIMEOUT -1`, `TIMEOUT needs a number, not "-1"`},
		{`WAIT "x" TIMEOUT 1 TIMEOUT 2`, "TIMEOUT is given twice"},
		{`WAIT "x" ROW 2`, `WAIT does not take "ROW"`},
		{`WAIT SCREEN "x" ROW 0`, `ROW needs a whole number from 1, not "0"`},
		{`WAIT SCREEN "x" ROW 2.5`, `ROW needs a whole number from 1, not "2.5"`},
		{`WAIT MATCH "a(b"`, "the regular expression is not valid, missing closing )"},
		{`WAIT QUIET`, "WAIT QUIET needs a number"},
		{`WAIT INPUT 5`, `WAIT INPUT does not take "5"`},
		{`EXPECT CURSOR 3`, "EXPECT CURSOR needs a whole number from 1"},
		{`EXPECT CURSOR 3 "1"`, "EXPECT CURSOR needs a whole number from 1, not a string"},
		{`KEY`, "KEY needs a key name"},
		{`KEY GOLDEN`, `"GOLDEN" is not a key name`},
		{`KEY DOWN*0`, `"0" is not a repeat count`},
		{`KEY DOWN*1001`, "DOWN*1001 repeats a key more than 1000 times"},
		{`KEY "abc"`, "KEY takes key names, not a string (use SEND for text)"},
		{`SLEEP 1.`, `SLEEP needs a number, not "1."`},
		{`CAPTURE`, "CAPTURE must be followed by OFF or ON"},
		{`SET`, "SET must be followed by FAILURE, KEYDELAY, KEYNAMES, SIZE, TIMEOUT or TRACE"},
		{`SET FAILURE`, "SET FAILURE must be followed by CONTINUE or STOP"},
		{`SET FAILURE MAYBE`, "SET FAILURE must be followed by CONTINUE or STOP"},
		{`SET "x"`, "SET must be followed by FAILURE, KEYDELAY, KEYNAMES, SIZE, TIMEOUT or TRACE"},
	}

	for _, c := range cases {
		_, err := Parse("BAD.SCRIPT", "! first line\n\n"+c.src+"\nEXIT\n")

		var se *SyntaxError
		if !errors.As(err, &se) {
			t.Errorf("%s: %v", c.src, err)

			continue
		}

		if se.Line != 3 || se.Reason != c.reason || se.Script != "BAD.SCRIPT" {
			t.Errorf("%s: line %d %q, want line 3 %q", c.src, se.Line, se.Reason, c.reason)
		}

		if se.Error() != "syntax error in script BAD.SCRIPT at line 3" {
			t.Errorf("%s: %q", c.src, se.Error())
		}
	}
}

// TestParseLineEnds checks that a script with CR LF line ends, or none at
// the end, parses as one with LF.
func TestParseLineEnds(t *testing.T) {
	t.Parallel()

	sc, err := Parse("CRLF", "WAIT INPUT\r\nTYPE \"X\"\r\nEXIT")
	if err != nil {
		t.Fatal(err)
	}

	if len(sc.Statements) != 3 || sc.Statements[1].Strings[0] != "X" || sc.Statements[2].Line != 3 {
		t.Errorf("%+v", sc.Statements)
	}
}

// TestKeywords checks the statement table's keywords against Decision 2's
// list, with Phase 170's SET KEYNAMES, Phase 176's WATCH, SYNC, and TYPE FILE,
// Phase 177's FAIL and TYPE PASSWORD, Phase 178's RECEIVE FILE, and
// Phase 198's ATTACH REEL and DETACH REEL, and Phase 202's ATTACH DISK
// and DETACH DISK.
func TestKeywords(t *testing.T) {
	t.Parallel()

	want := []string{
		"ATTACH DISK", "ATTACH REEL", "CAPTURE OFF", "CAPTURE ON", "DETACH DISK", "DETACH REEL", "EXIT", "EXPECT", "EXPECT CURSOR", "EXPECT SCREEN",
		"FAIL", "HANGUP", "INTERACT", "KEY", "NOTE", "PAUSE", "RECEIVE FILE", "SAY", "SCREEN", "SEND", "SET FAILURE CONTINUE",
		"SET FAILURE STOP", "SET KEYDELAY", "SET KEYNAMES EDT", "SET KEYNAMES VT100", "SET SIZE", "SET TIMEOUT",
		"SET TRACE CALLS", "SET TRACE STATEMENTS", "SLEEP", "SYNC", "SYNC QUIET", "TYPE", "TYPE FILE", "TYPE PASSWORD", "WAIT",
		"WAIT END", "WAIT INPUT", "WAIT MATCH", "WAIT QUIET", "WAIT SCREEN", "WATCH",
	}

	if got := Keywords(); !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
}
