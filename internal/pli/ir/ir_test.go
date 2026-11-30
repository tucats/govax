package ir

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/pli/diag"
	"github.com/tucats/govax/internal/pli/lex"
	"github.com/tucats/govax/internal/pli/parse"
	"github.com/tucats/govax/internal/pli/prep"
	"github.com/tucats/govax/internal/pli/sema"
	"github.com/tucats/govax/internal/pli/source"
)

// update rewrites the golden files from what lowering produces:
// go test ./internal/pli/ir -update. Review the diff before committing.
var update = flag.Bool("update", false, "rewrite the golden .ir files")

// lowerLines compiles a file of the lines given through sema and lowers
// it, failing the test if anything but a warning was reported, or if Check
// finds a routine wrong.
func lowerLines(t *testing.T, lines ...string) *Program {
	t.Helper()

	var messages diag.List

	text := source.Read([]*source.File{{Spec: "T.PLI", Lines: lines}}, nil, &messages)
	prog := sema.Analyze(parse.Parse(prep.Process(lex.Lex(text, &messages), &messages), &messages), &messages)

	if messages.Failed() {
		for _, m := range messages.Messages() {
			t.Errorf("%d:%d %s %s", m.Pos.Line, m.Pos.Column, m.Ident, m.Text)
		}

		t.FailNow()
	}

	lowered := Lower(prog)

	for _, r := range lowered.Routines {
		if err := Check(r); err != nil {
			t.Fatalf("Check: %v\n%s", err, Dump(lowered))
		}
	}

	return lowered
}

// TestGolden lowers each testdata/*.pli and compares the dump with its .ir
// file.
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
			got := Dump(lowerLines(t, lines...))
			want := strings.TrimSuffix(src, ".pli") + ".ir"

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
