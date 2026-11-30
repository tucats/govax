package sema

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/pli/diag"
	"github.com/tucats/govax/internal/pli/lex"
	"github.com/tucats/govax/internal/pli/parse"
	"github.com/tucats/govax/internal/pli/prep"
	"github.com/tucats/govax/internal/pli/source"
)

// update rewrites the golden files from what sema produces:
// go test ./internal/pli/sema -update. Review the diff before committing.
var update = flag.Bool("update", false, "rewrite the golden .sema files")

// analyzeLines analyzes a file of the lines given, through the source
// pass, the lexer, and the parser, and returns the program and the
// messages.
func analyzeLines(lines ...string) (*Program, []diag.Message) {
	var messages diag.List

	text := source.Read([]*source.File{{Spec: "T.PLI", Lines: lines}}, nil, &messages)
	file := parse.Parse(prep.Process(lex.Lex(text, &messages), &messages), &messages)
	prog := Analyze(file, &messages)

	return prog, messages.Messages()
}

// golden is an analysis's golden form: the program's dump, then each
// message as line:column, identifier, and text.
func golden(prog *Program, messages []diag.Message) string {
	var b strings.Builder

	b.WriteString(Dump(prog))

	if len(messages) > 0 {
		b.WriteString("--- messages\n")

		for _, m := range messages {
			fmt.Fprintf(&b, "%d:%d %s %s\n", m.Pos.Line, m.Pos.Column, m.Ident, m.Text)
		}
	}

	return b.String()
}

// TestGolden analyzes each testdata/*.pli and compares the program and
// messages with its .sema file.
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
			got := golden(analyzeLines(lines...))
			want := strings.TrimSuffix(src, ".pli") + ".sema"

			if *update {
				if err := os.WriteFile(want, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}

				return
			}

			data, err = os.ReadFile(want)
			if err != nil {
				t.Fatalf("%v (run with -update to create it)", err)
			}

			if got != string(data) {
				t.Errorf("%s differs from its golden file:\n%s", src, got)
			}
		})
	}
}

// TestCleanSources checks that the sources meant to be correct give no
// message.
func TestCleanSources(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"squares", "subset", "types"} {
		data, err := os.ReadFile("testdata/" + name + ".pli")
		if err != nil {
			t.Fatal(err)
		}

		_, messages := analyzeLines(strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")...)
		for _, m := range messages {
			t.Errorf("%s: %s", name, m)
		}
	}
}

// TestPrecisionRules checks the conversions between binary and decimal
// precision against the tables of A.3.3 and A.5.2.
func TestPrecisionRules(t *testing.T) {
	t.Parallel()

	binary := map[int]int{1: 5, 2: 8, 3: 11, 4: 15, 5: 18, 9: 31, 10: 31, 31: 31}
	for p, want := range binary {
		if got := BinaryFromDecimal(p); got != want {
			t.Errorf("BinaryFromDecimal(%d) = %d, want %d", p, got, want)
		}
	}

	// A.5.2's table: the decimal precision of FIXED BINARY(p).
	decimal := []struct{ lo, hi, want int }{
		{1, 3, 2}, {4, 6, 3}, {7, 9, 4}, {10, 13, 5}, {14, 16, 6},
		{17, 19, 7}, {20, 23, 8}, {24, 26, 9}, {27, 29, 10}, {30, 31, 11},
	}
	for _, row := range decimal {
		for p := row.lo; p <= row.hi; p++ {
			if got := DecimalFromBinary(p); got != row.want {
				t.Errorf("DecimalFromBinary(%d) = %d, want %d", p, got, row.want)
			}
		}
	}
}

// TestEveryMessageKnown checks that every message sema reports is in
// diag's table (Report would panic otherwise) by analyzing every source.
func TestEveryMessageKnown(t *testing.T) {
	t.Parallel()

	sources, _ := filepath.Glob("testdata/*.pli")
	for _, src := range sources {
		data, _ := os.ReadFile(src)
		for _, m := range func() []diag.Message {
			_, ms := analyzeLines(strings.Split(string(data), "\n")...)

			return ms
		}() {
			if _, ok := diag.Known(m.Ident); !ok {
				t.Errorf("%s: unknown message %s", src, m.Ident)
			}
		}
	}
}
