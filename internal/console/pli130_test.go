package console

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The Phase 130 probe (docs/planning/PHASE-130 - PLI and VMS.md, A.12;
// testdata/pli130): a condition signaled in an AST routine, continued by
// the main routine's handler, and one unwound out of an AST to the main
// routine, after which a third AST is declared. govax's run is held to
// VMS's, vax/pli130-vax.txt, line for line, once the VAX has run it;
// until then, to what the manuals settle (pli130Manual).

// pli130Manual are the lines the manuals settle, each matched as a
// prefix: the handler is called, in the frame that established it, with
// LIB$SIGNAL's one argument (a count of 3: the condition, PC, and PSL),
// and SS$_CONTINUE goes on after the signal; $UNWIND with no depth goes
// to the establisher's caller at the new PC. The depths, and whether the
// third AST is delivered after the unwind, are the probe's questions.
var pli130Manual = []string{
	"T1 AST1 before",
	"H1 0800A3C3 d=",
	"T1 AST1 after",
	"T1 MAIN after",
	"H2 0800A3CB d=",
	"T2 RESUME",
	"T2 DCLAST 00000001 ran=",
	"T2 SETAST ",
	"E",
}

func TestPLI130Probe(t *testing.T) {
	t.Parallel()

	dir := filepath.Join("..", "..", "testdata", "pli130")

	src, err := os.ReadFile(filepath.Join(dir, "pli130.mar"))
	if err != nil {
		t.Fatal(err)
	}

	r0, out := runMacroProgram(t, string(src))
	if r0 != 1 {
		t.Errorf("the program's status = %#x, want 1", r0)
	}

	got := strings.Split(strings.TrimRight(strings.ReplaceAll(out, "\r", ""), "\n"), "\n")

	want, err := os.ReadFile(filepath.Join(dir, "vax", "pli130-vax.txt"))
	if os.IsNotExist(err) {
		if len(got) != len(pli130Manual) {
			t.Fatalf("%d lines, want %d:\n%s", len(got), len(pli130Manual), strings.Join(got, "\n"))
		}

		for i, prefix := range pli130Manual {
			if !strings.HasPrefix(got[i], prefix) {
				t.Errorf("line %d is %q, want it to begin %q", i+1, got[i], prefix)
			}
		}

		return
	} else if err != nil {
		t.Fatal(err)
	}

	wantLines := strings.Split(strings.TrimRight(strings.ReplaceAll(string(want), "\r", ""), "\n"), "\n")
	for i := range max(len(got), len(wantLines)) {
		if at(got, i) != at(wantLines, i) {
			t.Errorf("line %d: govax %q, VMS %q", i+1, at(got, i), at(wantLines, i))
		}
	}
}
