package console

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/testproc"
)

// The PL/I end-to-end harness (docs/planning/PHASE-120 - PLI first
// light.md, subtask 9; PHASE-119's Decision 20): each testdata/pli/name.pli
// is compiled by PLI, assembled by MACRO, linked by LINK against
// GOVAX$PLIRTL, and run, and what it prints is compared with name.out, the
// expected terminal output followed by SHOW SYMBOL's line for $STATUS. PLI,
// MACRO, and LINK must say nothing. The expected output is worked by hand
// from the manual's rules and the phase docs' choices, never copied from a
// run. A file of another type in the directory (name.inc, a file a
// program's %INCLUDE names) is copied to the volume before any program
// runs. A program that reads the terminal will have name.in, the lines
// typed, once PL/I has GET (Phase 128).
//
// A program a trap ends (FIXEDOVERFLOW, until Phase 127's conditions) has
// VMS's catch-all message and traceback in its output; their addresses
// aren't compared (maskCodeAddresses).
//
// The test terminal is 80 columns wide, so that is SYSPRINT's line size
// here.

// pliPrograms is the harness's directory.
var pliPrograms = filepath.Join("..", "..", "testdata", "pli")

// pliPagingPrograms are the programs also run with paging on (Decision 20:
// both paging modes for a subset).
var pliPagingPrograms = []string{"arith", "arrays", "chars", "euclid", "initial", "layout", "loops", "overflow", "squares", "statics", "structs"}

// TestPLIPrograms runs the PL/I corpus in shards of corpusShardSize
// programs, each shard a subtest in a process of its own, so the shards run
// in parallel and no one subtest runs long (the 30-second rule, checked by
// tools/testtimes). Each shard runs its programs with paging off, and those
// in pliPagingPrograms with paging on, each loader on a console of its own.
func TestPLIPrograms(t *testing.T) {
	testproc.Parallel(t)

	sources, err := filepath.Glob(filepath.Join(pliPrograms, "*.pli"))
	if err != nil || len(sources) == 0 {
		t.Fatalf("no programs in %s (%v)", pliPrograms, err)
	}

	slices.Sort(sources)

	for shard := range slices.Chunk(sources, corpusShardSize) {
		first := strings.TrimSuffix(filepath.Base(shard[0]), ".pli")
		last := strings.TrimSuffix(filepath.Base(shard[len(shard)-1]), ".pli")

		t.Run(first+"-"+last, func(t *testing.T) {
			if testproc.Isolate(t) {
				return
			}

			eachLoader(t, func(t *testing.T, paging bool) {
				runPLIShard(t, shard, paging)
			})
		})
	}
}

// runPLIShard compiles, assembles, links, and runs each source on one
// console, with paging as given.
func runPLIShard(t *testing.T, sources []string, paging bool) {
	t.Helper()

	d, c, buf := shareFindConsole(t, paging)

	copyPLIIncludes(t, c)

	for _, source := range sources {
		name := strings.TrimSuffix(filepath.Base(source), ".pli")
		if paging && !slices.Contains(pliPagingPrograms, name) {
			continue
		}

		t.Run(name, func(t *testing.T) {
			text, err := os.ReadFile(source)
			if err != nil {
				t.Fatal(err)
			}

			want, err := os.ReadFile(strings.TrimSuffix(source, ".pli") + ".out")
			if err != nil {
				t.Fatal(err)
			}

			upper := strings.ToUpper(name)
			deleteFilesAfter(t, d, upper)

			if _, err := c.ContainerSession.CreateRecordFile(rms.FileLocation{Name: "DUA1:[000000]" + upper + ".PLI"},
				rms.TextRecords, splitSource(string(text))); err != nil {
				t.Fatal(err)
			}

			buf.Reset()

			for _, command := range []string{"PLI ", "MACRO ", "LINK "} {
				shareFindRun(t, d, command+upper)

				if out := buf.String(); out != "" {
					t.Fatalf("%s%s said:\n%s", command, upper, out)
				}
			}

			// A program ended by a trap shows where its code is, in the
			// message and the traceback, which moves whenever the code
			// generator changes; that isn't what the corpus checks.
			if got := shareRun(t, d, buf, upper); maskCodeAddresses(got) != maskCodeAddresses(string(want)) {
				t.Errorf("RUN %s printed:\n%s\nwant:\n%s", upper, got, want)
			}
		})
	}
}

// copyPLIIncludes copies every file of testdata/pli that isn't a program or
// an expected output to the volume's [000000], where a program's %INCLUDE
// finds it beside the program.
func copyPLIIncludes(t *testing.T, c *Console) {
	t.Helper()

	files, err := os.ReadDir(pliPrograms)
	if err != nil {
		t.Fatal(err)
	}

	for _, file := range files {
		switch filepath.Ext(file.Name()) {
		case ".pli", ".out", ".in", ".md", "":
			continue
		}

		if strings.HasPrefix(file.Name(), ".") {
			continue
		}

		text, err := os.ReadFile(filepath.Join(pliPrograms, file.Name()))
		if err != nil {
			t.Fatal(err)
		}

		if _, err := c.ContainerSession.CreateRecordFile(rms.FileLocation{Name: "DUA1:[000000]" + strings.ToUpper(file.Name())},
			rms.TextRecords, splitSource(string(text))); err != nil {
			t.Fatal(err)
		}
	}
}
