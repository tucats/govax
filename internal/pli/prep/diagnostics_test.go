package prep

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/pli/diag"
	"github.com/tucats/govax/internal/pli/source"
)

// processWith runs a file named T.PLI of the lines given through this pass
// with opts, and returns what it made and the messages.
func processWith(opts Options, lines ...string) (*Output, []diag.Message) {
	var messages diag.List

	out := Process([]*source.File{{Spec: "T.PLI", Lines: lines}}, opts, &messages)

	return out, messages.Messages()
}

// TestUserDiagnostics checks %INFORM, %WARN, %ERROR, and %FATAL: each
// message's severity and text, the counts the built-ins return, and the end
// a %FATAL makes.
func TestUserDiagnostics(t *testing.T) {
	t.Parallel()

	tokens, vars, idents := run(
		"%DECLARE (E, W, I) FIXED;",
		"%INFORM 'one';",
		"%WARN 'two' || 'three';",
		"%ERROR 5;",
		"%DECLARE D;",
		"%D = Q;", // PREPUNDECL: not counted
		"%E = ERROR(); %W = WARN(); %I = INFORM();",
		"X = 1;")

	if idents != "USERDIAG,USERDIAG,USERDIAG,PREPUNDECL" {
		t.Errorf("messages %s", idents)
	}

	if vars["E"] != "1" || vars["W"] != "1" || vars["I"] != "1" {
		t.Errorf("counts: ERROR %s, WARN %s, INFORM %s; want 1 each", vars["E"], vars["W"], vars["I"])
	}

	if tokens != "X = 1 ;" {
		t.Errorf("tokens %q", tokens)
	}

	_, messages := processWith(Options{},
		"%INFORM 'one';",
		"  %WARN 'two' || 'three';",
		"%ERROR 5;",
		"%FATAL '"+strings.Repeat("ABCDEFGHIJ", 7)+"';")

	want := []string{
		"%PLIG-I-USERDIAG, one",
		"%PLIG-W-USERDIAG, twothree\n  at line 2 of T.PLI\n    %WARN 'two' || 'three';\n    ^",
		"%PLIG-E-USERDIAG,             5",
		"%PLIG-F-USERDIAG, " + strings.Repeat("ABCDEFGHIJ", 6) + "ABCD",
	}

	for i, w := range want {
		switch {
		case i >= len(messages):
			t.Errorf("no message %d", i)
		case !strings.HasPrefix(messages[i].String(), w):
			t.Errorf("message %d:\n%s\nwant\n%s", i, messages[i], w)
		}
	}

	// A message whose expression fails is the failure's alone.
	if _, _, idents := run("%ERROR 1/0;", "%FATAL;", "X;"); idents != "ZERODIVIDE,EXPECTED" {
		t.Errorf("failing expressions: messages %s", idents)
	}
}

// TestFatal checks that a %FATAL ends the compilation: nothing after it is
// read or handed on, and nothing left open is reported.
func TestFatal(t *testing.T) {
	t.Parallel()

	fs := &files{lines: map[string][]string{"LATER.PLI": {"L;"}}}

	out, messages := include(fs,
		"A;",
		"%DO;",
		"%FATAL 'stop';",
		"B;",
		"%INCLUDE 'LATER';",
		"%END;")

	if idents(messages) != "USERDIAG" || messages[0].Severity != diag.Fatal {
		t.Errorf("messages %v", messages)
	}

	if got := texts(out.Tokens); got != "A ;" {
		t.Errorf("tokens %q", got)
	}

	if len(fs.opened) != 0 {
		t.Errorf("opened %v after the %%FATAL", fs.opened)
	}

	if len(out.Lines) != 6 {
		t.Errorf("%d lines recorded, want every line of the file", len(out.Lines))
	}

	// A %FATAL in a procedure ends the call and everything after it, and a
	// %FATAL in a branch not taken does nothing.
	tokens, _, idents := run(
		"%P: PROC RETURNS(FIXED); FATAL 'in P'; RETURN (1); END;",
		"%IF 0 %THEN %FATAL 'not taken';",
		"A;",
		"%DECLARE X;",
		"%X = P();",
		"B;")

	if idents != "USERDIAG" || tokens != "A ;" {
		t.Errorf("in a procedure: tokens %q, messages %s", tokens, idents)
	}

	// The manual's 3.5 example, at 2 p.m. and at 9 p.m.
	example := []string{
		"%IF SUBSTR(TIME(),1,2) > 7 & SUBSTR(TIME(),1,2) < 18",
		"%THEN",
		"%FATAL 'Please compile this outside of prime time';",
		"X = 1;",
	}

	_, messages = processWith(Options{Compiled: compiledAt}, example...)
	if len(messages) != 1 || !strings.HasPrefix(messages[0].String(),
		"%PLIG-F-USERDIAG, Please compile this outside of prime time") {
		t.Errorf("at 2 p.m.: %v", messages)
	}

	out, messages = processWith(Options{Compiled: compiledAt.Add(7 * time.Hour)}, example...)
	if len(messages) != 0 || texts(out.Tokens) != "X = 1 ;" {
		t.Errorf("at 9 p.m.: %v, %q", messages, texts(out.Tokens))
	}
}

// TestLine checks LINE(): the line a statement's semicolon is on, in its
// own file, and in a procedure the line of the statement calling it.
func TestLine(t *testing.T) {
	t.Parallel()

	_, vars, idents := run(
		"%DECLARE (A, B, C, D) FIXED;",
		"%A = LINE();",
		"%B =",
		"  LINE()",
		"  ;",
		"%L: PROC RETURNS(FIXED); RETURN (LINE()); END;",
		"",
		"%C = L();",
		"%IF LINE() = 9 %THEN %D = 1;")

	if idents != "" {
		t.Errorf("messages %s", idents)
	}

	for name, want := range map[string]string{"A": "2", "B": "5", "C": "8", "D": "1"} {
		if vars[name] != want {
			t.Errorf("%s = %s, want %s", name, vars[name], want)
		}
	}

	// In an included file, its own line numbers.
	fs := &files{lines: map[string][]string{"INC.PLI": {"", "%WARN 'line ' || TRIM(LINE());"}}}

	_, messages := include(fs, "X;", "%INCLUDE 'INC';")
	if len(messages) != 1 || messages[0].Text != "line 2" {
		t.Errorf("in an included file: %v", messages)
	}

	// From program text, the line the invocation has been read to.
	tokens, _, _ := run(
		"%P: PROC(A) RETURNS(FIXED); RETURN (LINE()); END;",
		"X = P(",
		"  1);")

	if tokens != "X = 3 ;" {
		t.Errorf("from program text: %q", tokens)
	}
}

// TestVariant checks VARIANT(): /VARIANT's value, and the manual's example
// of choosing an %INCLUDE file by it (20.2.4.4).
func TestVariant(t *testing.T) {
	t.Parallel()

	example := []string{
		"%IF VARIANT() = 'SPECIAL'",
		"%THEN",
		"%INCLUDE 'SPECIAL.SRC';",
		"%IF VARIANT() = 'NONE'",
		"%THEN;",
		"X = 1;",
	}

	for _, c := range []struct {
		variant, tokens, opened string
	}{
		{"SPECIAL", "S = 1 ; X = 1 ;", "SPECIAL.SRC"},
		{"NONE", "X = 1 ;", ""},
		{"", "X = 1 ;", ""},
		{"special", "X = 1 ;", ""},
	} {
		fs := &files{lines: map[string][]string{"SPECIAL.SRC": {"S = 1;"}}}

		var messages diag.List

		out := Process([]*source.File{{Spec: "T.PLI", Lines: example}}, Options{Opener: fs, Variant: c.variant}, &messages)

		if got := texts(out.Tokens); got != c.tokens || strings.Join(fs.opened, " ") != c.opened || len(messages.Messages()) != 0 {
			t.Errorf("/VARIANT=%q: tokens %q, opened %v, messages %v", c.variant, got, fs.opened, messages.Messages())
		}
	}
}

// TestListingControls checks that the listing controls are recorded where
// they are obeyed, %TITLE's and %SBTTL's text cut to 30 characters, and
// that those passed over, and those with mistakes, aren't.
func TestListingControls(t *testing.T) {
	t.Parallel()

	out, messages := processWith(Options{},
		"%NOLIST_SOURCE;",
		"X = 1;",
		"%LIST_SOURCE; %PAGE;",
		"%TITLE 'Ledger ' || 'update program, version two';",
		"%IF 0 %THEN %LIST_ALL;",
		"%SBTTL",
		"  'V' || 3",
		"  ;",
		"%PAGE X;",
		"%LIST_MACHINE",
		"Y;")

	if idents(messages) != "EXPECTED,EXPECTED" {
		t.Errorf("messages %v", messages)
	}

	var got []string
	for _, c := range out.Controls {
		got = append(got, fmt.Sprintf("%s@%d-%d:%q", c.Statement, c.At.Line.Number, c.End.Number, c.Text))
	}

	want := []string{
		`NOLIST_SOURCE@1-1:""`,
		`LIST_SOURCE@3-3:""`,
		`PAGE@3-3:""`,
		`TITLE@4-4:"Ledger update program, version"`,
		`SBTTL@6-8:"V            3"`,
	}

	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("controls\n got %v\nwant %v", got, want)
	}

	// %DICTIONARY can't be obeyed.
	if _, _, idents := run("%DICTIONARY 'ACCOUNTS';", "X;"); idents != "NOCDD" {
		t.Errorf("%%DICTIONARY: messages %s", idents)
	}
}

// TestMarks checks each line's marks: comments only, text passed over, a
// procedure's definition, and included lines.
func TestMarks(t *testing.T) {
	t.Parallel()

	fs := &files{lines: map[string][]string{"INC.PLI": {"I = 1;", "/* included */"}}}

	out, messages := include(fs,
		"/* a comment */",               // 1 |
		"",                              // 2
		"%IF 0 %THEN %DO;",              // 3
		"  A = 1;",                      // 4 *
		"  /* passed */",                // 5 |
		"%END;",                         // 6 *
		"%ELSE %DO;",                    // 7
		"  B = 2;",                      // 8
		"%END;",                         // 9
		"%P: PROC RETURNS(FIXED);",      // 10 P
		"  RETURN (1);",                 // 11 P
		"END;",                          // 12 P
		"%INCLUDE 'INC';",               // 13, then INC's 1 I and 2 |I
		"%IF 1 %THEN %DO; C = 3; %END;", // 14
		"%ELSE %DO;",                    // 15 *
		"  D = 4; %END;",                // 16 *
		"S = 'two", "lines';",           // 17, 18
		"%GOTO L;", // 19
		"E = 5;",   // 20 *
		"%L: ;")    // 21

	if len(messages) != 0 {
		t.Fatalf("messages %v", messages)
	}

	var got []string
	for i, line := range out.Lines {
		got = append(got, fmt.Sprintf("%s:%d%s", line.File.Spec, line.Number, out.Marks[i]))
	}

	want := "MAIN.PLI:1| MAIN.PLI:2 MAIN.PLI:3 MAIN.PLI:4* MAIN.PLI:5| MAIN.PLI:6* " +
		"MAIN.PLI:7 MAIN.PLI:8 MAIN.PLI:9 MAIN.PLI:10 MAIN.PLI:11P MAIN.PLI:12P " +
		"MAIN.PLI:13 INC.PLI:1I INC.PLI:2|I MAIN.PLI:14 MAIN.PLI:15* MAIN.PLI:16* " +
		"MAIN.PLI:17 MAIN.PLI:18 MAIN.PLI:19 MAIN.PLI:20* MAIN.PLI:21"

	if strings.Join(got, " ") != want {
		t.Errorf("marks\n got %s\nwant %s", strings.Join(got, " "), want)
	}

	// A definition in text passed over is both.
	out, _ = include(fs, "%IF 0 %THEN %DO;", "%Q: PROC RETURNS(FIXED);", "RETURN (1); END;", "%END;")
	if got := out.Marks[2].String(); got != "*P" {
		t.Errorf("a definition passed over: %q", got)
	}
}
