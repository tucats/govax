package parse

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/pli/ast"
	"github.com/tucats/govax/internal/pli/diag"
	"github.com/tucats/govax/internal/pli/lex"
	"github.com/tucats/govax/internal/pli/source"
)

// update rewrites the golden files from what the parser produces:
// go test ./internal/pli/parse -update. Review the diff before committing.
var update = flag.Bool("update", false, "rewrite the golden .ast files")

// parseLines parses a file of the lines given, through the source pass and
// the lexer, and returns the tree and the messages.
func parseLines(lines ...string) (*ast.File, []diag.Message) {
	var messages diag.List

	text := source.Read([]*source.File{{Spec: "T.PLI", Lines: lines}}, nil, &messages)
	file := Parse(lex.Lex(text, &messages), &messages)

	return file, messages.Messages()
}

// golden is a parse's golden form: the tree's dump, then each message as
// line:column, identifier, and text.
func golden(file *ast.File, messages []diag.Message) string {
	var b strings.Builder

	b.WriteString(ast.Dump(file))

	if len(messages) > 0 {
		b.WriteString("--- messages\n")

		for _, m := range messages {
			fmt.Fprintf(&b, "%d:%d %s %s\n", m.Pos.Line, m.Pos.Column, m.Ident, m.Text)
		}
	}

	return b.String()
}

// TestGolden parses each testdata/*.pli and compares the tree and messages
// with its .ast file.
func TestGolden(t *testing.T) {
	t.Parallel()

	sources, err := filepath.Glob("testdata/*.pli")
	if err != nil || len(sources) == 0 {
		t.Fatalf("no test sources: %v", err)
	}

	for _, src := range sources {
		t.Run(filepath.Base(src), func(t *testing.T) {
			t.Parallel()

			data, err := os.ReadFile(src)
			if err != nil {
				t.Fatal(err)
			}

			lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
			got := golden(parseLines(lines...))
			want := strings.TrimSuffix(src, ".pli") + ".ast"

			if *update {
				if err := os.WriteFile(want, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}

				return
			}

			expected, err := os.ReadFile(want)
			if err != nil {
				t.Fatalf("%v (run with -update to make it)", err)
			}

			if got != string(expected) {
				t.Errorf("%s differs:\n%s\nwant:\n%s", src, got, expected)
			}
		})
	}
}

// TestCleanSources checks that the golden sources meant to be correct
// parse with no message.
func TestCleanSources(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"squares", "subset", "keywords", "statements"} {
		data, err := os.ReadFile(filepath.Join("testdata", name+".pli"))
		if err != nil {
			t.Fatal(err)
		}

		if _, messages := parseLines(strings.Split(string(data), "\n")...); len(messages) > 0 {
			t.Errorf("%s: %v", name, messages)
		}
	}
}

// TestPrecedence checks Table 12-2's priorities and associativity, one
// expression at a time.
func TestPrecedence(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"A + B * C":         "(A + (B * C))",
		"A - B - C":         "((A - B) - C)",
		"A / B * C":         "((A / B) * C)",
		"A ** B ** C":       "(A ** (B ** C))",
		"-A ** 2":           "(-(A ** 2))",
		"A ** -B":           "(A ** (-B))",
		"- - A":             "(-(-A))",
		"A || B + C":        "(A || (B + C))",
		"A = B || C":        "(A = (B || C))",
		"A < B & C > D":     "((A < B) & (C > D))",
		"A | B & C":         "(A | (B & C))",
		"A ! B !! C":        "(A | (B || C))",
		"^A = B":            "((^A) = B)",
		"(A + B) * C":       "((A + B) * C)",
		"F(A, B + 1)(2)":    "F(A, (B + 1))(2)",
		"S.T(1).U":          "S.T(1).U",
		"P -> Q.R":          "P->Q.R",
		"X(*, 1)":           "X(*, 1)",
		"DATE()":            "DATE()",
		"'AB' || (2)'1'B":   "('AB' || (2)'1'B)",
		"A ^= B ^< C ^> D":  "(((A ^= B) ^< C) ^> D)",
		"1 + 2.5E3 - .5":    "((1 + 2.5E3) - .5)",
		"A >= B | A <= B":   "((A >= B) | (A <= B))",
		"+A * -B":           "((+A) * (-B))",
		"A * B ** C * D":    "((A * (B ** C)) * D)",
		"A + B = C - D & E": "(((A + B) = (C - D)) & E)",
	}

	for text, want := range cases {
		file, messages := parseLines("X = " + text + ";")
		if len(messages) > 0 || len(file.Outside) != 1 {
			t.Errorf("%s: %v", text, messages)

			continue
		}

		a, ok := file.Outside[0].(*ast.Assign)
		if !ok {
			t.Errorf("%s: a %T", text, file.Outside[0])

			continue
		}

		if got := ast.Expression(a.Value); got != want {
			t.Errorf("%s: %s, want %s", text, got, want)
		}
	}
}

// TestBadTokenSilent checks that a statement holding a token the lexer
// couldn't read gets only the lexer's message, and that its group is still
// parsed.
func TestBadTokenSilent(t *testing.T) {
	t.Parallel()

	file, messages := parseLines("P: PROC;", "DO I = 1TO 5;", "X = 1;", "END;", "END P;")

	if len(messages) != 1 || messages[0].Ident != "BADNUMBER" {
		t.Fatalf("messages: %v", messages)
	}

	if len(file.Procedures) != 1 || file.Procedures[0].End == nil {
		t.Fatalf("procedure not closed:\n%s", ast.Dump(file))
	}

	bad, ok := file.Procedures[0].Body[0].(*ast.Bad)
	if !ok || len(bad.Body) != 1 || bad.End == nil {
		t.Errorf("the bad DO's group wasn't kept:\n%s", ast.Dump(file))
	}
}

// TestEveryMessageKnown checks that each message the parser reports in
// the golden error source is in diag's table, and that every one of the
// parser's messages is reached by it.
func TestEveryMessageKnown(t *testing.T) {
	t.Parallel()

	data, err := os.ReadFile("testdata/errors.pli")
	if err != nil {
		t.Fatal(err)
	}

	_, messages := parseLines(strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")...)
	seen := map[string]bool{}

	for _, m := range messages {
		if _, ok := diag.Known(m.Ident); !ok {
			t.Errorf("unknown message %s", m.Ident)
		}

		seen[m.Ident] = true
	}

	for _, ident := range []string{
		"EXPECTED", "UNKNOWNSTMT", "MULTILABEL", "NOPROCNAME", "STRAYELSE", "BADACTION",
		"ACTIONLABEL", "ENDNAME", "ENDNOLABEL", "NOEND", "STRAYEND",
	} {
		if !seen[ident] {
			t.Errorf("errors.pli doesn't reach %s", ident)
		}
	}
}
