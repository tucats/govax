package prep

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/pli/diag"
	"github.com/tucats/govax/internal/pli/lex"
	"github.com/tucats/govax/internal/pli/source"
)

// update rewrites the golden files from what the pass produces:
// go test ./internal/pli/prep -update. Review the diff before committing.
var update = flag.Bool("update", false, "rewrite the golden .tokens files")

// process runs a file of the lines given through this pass, and returns
// the tokens and the messages.
func process(lines ...string) ([]lex.Token, []diag.Message) {
	var messages diag.List

	out := Process([]*source.File{{Spec: "T.PLI", Lines: lines}}, Options{}, &messages)

	return out.Tokens, messages.Messages()
}

// texts is the tokens' texts, blank separated, without the EOF.
func texts(tokens []lex.Token) string {
	var list []string
	for _, t := range tokens[:len(tokens)-1] {
		list = append(list, t.Text)
	}

	return strings.Join(list, " ")
}

// TestReplace checks what %REPLACE does to the tokens after it.
func TestReplace(t *testing.T) {
	t.Parallel()

	cases := []struct {
		lines  []string
		want   string
		idents string
	}{
		// Names after the statement are replaced, those before aren't.
		{[]string{"X = N; %REPLACE N BY 10; Y = N + n;"}, "X = N ; Y = 10 + 10 ;", ""},
		// Every kind of constant.
		{[]string{"%REPLACE A BY 2.5; %REPLACE B BY 1E3; %REPLACE C BY 'IT''S';", "%REPLACE D BY '1'B; X = A B C D;"},
			"X = 2.5 1E3 'IT''S' '1'B ;", ""},
		// A replicated string is one token.
		{[]string{"%REPLACE S BY (2)'AB'; X = S;"}, "X = (2)'AB' ;", ""},
		// A signed value is put in parentheses.
		{[]string{"%REPLACE LOW BY -5; %REPLACE UP BY +5; X = LOW ** 2 + UP;"}, "X = ( - 5 ) ** 2 + ( + 5 ) ;", ""},
		// A later %REPLACE of a name replaces it from there on, and its own
		// statement's name isn't replaced by the earlier one.
		{[]string{"%REPLACE N BY 1; X = N; %REPLACE N BY 2; Y = N;"}, "X = 1 ; Y = 2 ;", ""},
		// Blanks after the %, and across lines.
		{[]string{"% REPLACE N", "BY 3;X=N;"}, "X = 3 ;", ""},
		// Every part of a qualified name and a declaration's name too.
		{[]string{"%REPLACE M BY 4; DECLARE M FIXED; X = S.M;"}, "DECLARE 4 FIXED ; X = S . 4 ;", ""},
		// Wrong forms: reported, dropped through their semicolon, nothing
		// replaced.
		{[]string{"%REPLACE N BY X; Y = N;"}, "Y = N ;", "REPLFORM"},
		{[]string{"%REPLACE N 10; Y = N;"}, "Y = N ;", "REPLFORM"},
		{[]string{"%REPLACE N BY 10 20; Y = N;"}, "Y = N ;", "REPLFORM"},
		{[]string{"%REPLACE N BY -'A'; Y = N;"}, "Y = N ;", "REPLFORM"},
		{[]string{"%REPLACE 5 BY 10; Y = 5;"}, "Y = 5 ;", "REPLFORM"},
		{[]string{"%REPLACE N BY 10"}, "", "REPLFORM"},
		// A keyword can't be replaced.
		{[]string{"%REPLACE FIXED BY 10; DECLARE X FIXED;"}, "DECLARE X FIXED ;", "REPLKEYWORD"},
		{[]string{"%REPLACE then BY 1;"}, "", "REPLKEYWORD"},
		// %ACTIVATE of no variable declares one (replace_test.go).
		{[]string{"%ACTIVATE V; X = 1;"}, "X = 1 ;", "PREPIMPLICIT"},
		// %; is the null statement; a % before neither a word nor a
		// semicolon is left for the parser.
		{[]string{"% ; X = 1;"}, "X = 1 ;", ""},
		{[]string{"% 5; X = 1;"}, "% 5 ; X = 1 ;", ""},
	}

	for _, c := range cases {
		tokens, messages := process(c.lines...)

		var idents []string
		for _, m := range messages {
			idents = append(idents, m.Ident)
		}

		if got := texts(tokens); got != c.want {
			t.Errorf("%q: tokens %q, want %q", c.lines, got, c.want)
		}

		if got := strings.Join(idents, ","); got != c.idents {
			t.Errorf("%q: messages %s, want %s", c.lines, got, c.idents)
		}

		if tokens[len(tokens)-1].Kind != lex.EOF {
			t.Errorf("%q: the last token isn't EOF", c.lines)
		}
	}
}

// TestReplacedPlace checks that a replaced token keeps its use's place and
// records its %REPLACE's.
func TestReplacedPlace(t *testing.T) {
	t.Parallel()

	tokens, _ := process("%REPLACE N BY 10;", "  X = N;")
	n := tokens[2]

	if n.Text != "10" || n.Pos.Line.Number != 2 || n.Pos.Column != 7 {
		t.Errorf("the replaced token is %q at %d:%d", n.Text, n.Pos.Line.Number, n.Pos.Column)
	}

	o := n.Origin
	if o == nil || o.Maker != lex.Replace || o.Name != "N" || o.At.Line.Number != 1 || o.At.Column != 1 ||
		o.Use != n.Pos || o.Outer != nil {
		t.Errorf("the replaced token's Origin is %+v", o)
	}

	if n.Source == nil || string(n.Source.Chars[n.Start:n.End]) != "N" {
		t.Errorf("the replaced token's place in its text is not its use's")
	}

	if tokens[0].Origin != nil {
		t.Errorf("an unreplaced token has an Origin")
	}
}

// TestGolden runs each testdata/*.pli through the pass and compares the
// tokens and messages with its .tokens file.
func TestGolden(t *testing.T) {
	t.Parallel()

	sources, err := filepath.Glob("testdata/*.pli")
	if err != nil || len(sources) == 0 {
		t.Fatalf("no golden sources: %v", err)
	}

	for _, path := range sources {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}

		lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
		tokens, messages := process(lines...)

		var b strings.Builder

		b.WriteString(lex.Dump(tokens))

		for _, m := range messages {
			b.WriteString(m.String() + "\n")
		}

		golden := strings.TrimSuffix(path, ".pli") + ".tokens"

		if *update {
			if err := os.WriteFile(golden, []byte(b.String()), 0o644); err != nil {
				t.Fatal(err)
			}

			continue
		}

		want, err := os.ReadFile(golden)
		if err != nil {
			t.Fatalf("%v (run with -update to make it)", err)
		}

		if b.String() != string(want) {
			t.Errorf("%s differs from %s:\n%s", path, golden, b.String())
		}
	}
}
