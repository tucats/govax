package prep

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/pli/diag"
	"github.com/tucats/govax/internal/pli/lex"
	"github.com/tucats/govax/internal/pli/source"
)

// TestActivate checks %ACTIVATE and %DEACTIVATE: their forms, the implicit
// declaration, and their mistakes.
func TestActivate(t *testing.T) {
	t.Parallel()

	cases := []struct {
		lines          []string
		tokens, idents string
	}{
		// A declaration activates; %DEACTIVATE stops it; %ACTIVATE again.
		{[]string{"%DCL N; %N = 5; X = N;"}, "X = 5 ;", ""},
		{[]string{"%DCL N; %N = 5; %DEACTIVATE N; X = N;"}, "X = N ;", ""},
		{[]string{"%DCL N; %N = 5; %DEACT N; %ACT N; X = N;"}, "X = 5 ;", ""},
		// Lists, parentheses, and the options.
		{[]string{"%DCL (A, B, C); %A = 1; %B = 2; %C = 3; %DEACT (A, B), C; X = A + B + C;"}, "X = A + B + C ;", ""},
		{[]string{"%DCL (A, B, C); %DEACT (A, B), C; %ACTIVATE (A, B) RESCAN, C NORESCAN; X = A;"}, "X = 0 ;", ""},
		{[]string{"%DCL (A, B); %ACT ((A) NORESCAN, B) NORESCAN;"}, "", ""},
		// One name given both options.
		{[]string{"%DCL (A, B); %ACT (A NORESCAN, B) RESCAN;"}, "", "PREPRESCAN"},
		{[]string{"%DCL A; %ACT A NORESCAN, A RESCAN;"}, "", "PREPRESCAN"},
		// %ACTIVATE declares a name that is no variable, FIXED, once.
		{[]string{"%ACTIVATE V, V; %V = 7; X = V;"}, "X = 7 ;", "PREPIMPLICIT"},
		// %DEACTIVATE doesn't, and a failing statement changes nothing.
		{[]string{"%DCL N; %N = 4; %DEACT N, Q; X = N;"}, "X = 4 ;", "PREPUNDECL"},
		{[]string{"%DCL N; %N = 4; %DEACT N, 5; X = N;"}, "X = 4 ;", "EXPECTED"},
		{[]string{"%ACT V, 5; X = V;"}, "X = V ;", "EXPECTED"},
		// %DEACTIVATE takes no option.
		{[]string{"%DCL N; %DEACT N NORESCAN;"}, "", "EXPECTED"},
		// A %REPLACE name is no variable.
		{[]string{"%REPLACE R BY 3; %ACT R; X = R;"}, "X = 3 ;", "PREPREPLACE"},
	}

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

// TestReplacement checks what a variable's value becomes in program text,
// and rescanning.
func TestReplacement(t *testing.T) {
	t.Parallel()

	cases := []struct {
		lines          []string
		tokens, idents string
	}{
		// FIXED: its conversion to CHARACTER, a sign a token of its own.
		{[]string{"%DCL N; %N = -12; X = N;"}, "X = - 12 ;", ""},
		// CHARACTER: its characters as program text; apostrophes it holds
		// make a string constant (20.2.1).
		{[]string{"%DCL T CHAR; %T = 'Y + 1'; X = T;"}, "X = Y + 1 ;", ""},
		{[]string{"%DCL T CHAR; %T = '''Compiled'''; X = T;"}, "X = 'Compiled' ;", ""},
		{[]string{"%DCL T CHAR; X = T;"}, "X = ;", ""},
		// A comment in a value is a blank.
		{[]string{"%DCL T CHAR; %T = 'A/*x*/B'; X = T;"}, "X = A B ;", ""},
		// BIT: a bit-string constant (the review's question 6).
		{[]string{"%DCL B BIT; %B = '101'B; X = B;"}, "X = '1010000000000000000000000000000'B ;", ""},
		// Strings in the program aren't searched.
		{[]string{"%DCL N; X = 'N';"}, "X = 'N' ;", ""},
		// Names in preprocessor statements are read, not replaced; a
		// deactivated variable is still read (20.2.3.3's example).
		{[]string{"%DCL (A, B); %A = 1; %DEACT A; %B = A + A; C = A + B;"}, "C = A + 2 ;", ""},
		{[]string{"%DCL (A, B); %A = 1; %B = (A + A); C = A + B;"}, "C = 1 + 2 ;", ""},
		// Rescanning: a value's active names are replaced in turn.
		{[]string{"%DCL (S, T) CHAR; %S = 'T * 2'; %T = '3'; X = S;"}, "X = 3 * 2 ;", ""},
		{[]string{"%DCL (S, T) CHAR; %S = 'T * 2'; %T = '3'; %ACT S NORESCAN; X = S;"}, "X = T * 2 ;", ""},
		// A RESCAN value holding a NORESCAN name gets that name's value
		// unscanned.
		{[]string{"%DCL (S, T, U) CHAR; %S = 'T'; %T = 'U'; %U = '9'; %ACT T NORESCAN; X = S;"}, "X = U ;", ""},
		// A %REPLACE name in a rescanned value is replaced; in a NORESCAN
		// one it isn't; a %REPLACE constant is never rescanned.
		{[]string{"%REPLACE R BY 4; %DCL S CHAR; %S = 'R + 1'; X = S;"}, "X = 4 + 1 ;", ""},
		{[]string{"%REPLACE R BY 4; %DCL S CHAR; %S = 'R + 1'; %ACT S NORESCAN; X = S;"}, "X = R + 1 ;", ""},
		// A deactivated name in a rescanned value stays.
		{[]string{"%DCL (S, T) CHAR; %S = 'T'; %T = '3'; %DEACT T; X = S;"}, "X = T ;", ""},
		// A value of its own name: replaced to the limit, once reported.
		{[]string{"%DCL S CHAR; %S = 'S'; X = S;"}, "X = S ;", "PREPDEPTH"},
		// One that doubles stops at the limit too, not after 2**50 names:
		// the leftmost path reaches it, and every name after is left.
		{[]string{"%DCL S CHAR; %S = 'S + S'; X = S;"}, "X = " + strings.Repeat("S + ", maxDepth) + "S ;", "PREPDEPTH"},
		// Values that can't be program text stand for nothing.
		{[]string{"%DCL T CHAR; %T = '''abc'; X = T;"}, "X = ;", "PREPVALUE"},
		{[]string{"%DCL T CHAR; %T = 'A /* B'; X = T;"}, "X = ;", "PREPVALUE"},
		{[]string{"%DCL T CHAR; %T = '%X = 1'; Y = T;"}, "Y = ;", "PREPVALUE"},
		{[]string{"%DCL T CHAR; %T = '1A'; Y = T;"}, "Y = ;", "PREPVALUE"},
	}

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

// TestReplacedVariablePlace checks that a value's tokens keep their use's
// place, and that each records the chain of replacements that made it.
func TestReplacedVariablePlace(t *testing.T) {
	t.Parallel()

	tokens, _ := process("%DCL (S, T) CHAR;", "%S = 'T + 1'; %T = '7';", "  X = S;")

	// X = 7 + 1 ;
	seven, one := tokens[2], tokens[4]

	if seven.Text != "7" || seven.Pos.Line.Number != 3 || seven.Pos.Column != 7 {
		t.Errorf("the replaced token is %q at %d:%d", seven.Text, seven.Pos.Line.Number, seven.Pos.Column)
	}

	o := seven.Origin
	if o == nil || o.Maker != lex.Variable || o.Name != "T" || o.At.Line.Number != 1 || o.At.Column != 10 {
		t.Fatalf("7's Origin is %+v", o)
	}

	if outer := o.Outer; outer == nil || outer.Maker != lex.Variable || outer.Name != "S" || outer.Outer != nil {
		t.Errorf("7's outer Origin is %+v", outer)
	}

	if o := one.Origin; o == nil || o.Name != "S" || o.Outer != nil {
		t.Errorf("1's Origin is %+v", o)
	}

	if seven.Source == nil || string(seven.Source.Chars[seven.Start:seven.End]) != "S" {
		t.Errorf("the replaced token's place in its text is not its use's")
	}
}

// TestReplacementMessagesPoint checks where replacement's messages point:
// at the name the programmer wrote.
func TestReplacementMessagesPoint(t *testing.T) {
	t.Parallel()

	var messages diag.List

	Process([]*source.File{{Spec: "T.PLI", Lines: []string{
		"%DCL (S, T) CHAR;", "%S = 'T';", "%T = '''x';", "  X = S;",
	}}}, Options{}, &messages)

	m := messages.Messages()
	if len(m) != 1 || m[0].String() != "%PLIG-E-PREPVALUE, the value of T can't be put in the program: it has an unclosed string\n"+
		"  at line 4 of T.PLI\n    X = S;\n        ^" {
		t.Errorf("messages %q", m)
	}
}
