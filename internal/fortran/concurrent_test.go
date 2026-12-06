package fortran

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/tucats/govax/internal/asm"
)

// concurrentFiles is how many of each corpus's programs each of
// TestConcurrentCompiles's compiles takes.
const concurrentFiles = 8

// TestConcurrentCompiles compiles and assembles programs of the FORTRAN and
// Fortran 90 corpora on two goroutines at once. A DCL command's compile runs
// on a goroutine of its own while the machine goes on (docs/planning/PHASE-146
// - commands in Go.md, Decision 3), so two users' compiles can run together:
// under go test -race, this finds any state the compiler or MACRO share
// between them.
func TestConcurrentCompiles(t *testing.T) {
	t.Parallel()

	var files []File

	for _, corpus := range []struct{ dir, pattern string }{{"fortran", "*.for"}, {"fortran90", "*.f90"}} {
		names, err := filepath.Glob(filepath.Join("..", "..", "testdata", corpus.dir, corpus.pattern))
		if err != nil || len(names) < concurrentFiles {
			t.Fatalf("the %s corpus: %v (%d files)", corpus.dir, err, len(names))
		}

		for _, name := range names[:concurrentFiles] {
			text, err := os.ReadFile(name)
			if err != nil {
				t.Fatal(err)
			}

			stem := strings.ToUpper(strings.TrimSuffix(filepath.Base(name), filepath.Ext(name)))
			files = append(files, File{
				Spec: name, Name: stem, Free: strings.HasSuffix(name, ".f90"),
				Lines: strings.Split(strings.TrimRight(string(text), "\n"), "\n"),
			})
		}
	}

	lib, err := asm.SystemMacros()
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup

	for g := range 2 {
		wg.Go(func() {
			for i := range files {
				// The two goroutines take the files in opposite orders.
				f := files[i]
				if g == 1 {
					f = files[len(files)-1-i]
				}

				opts := testOptions
				opts.Optimize = true
				opts.F90 = f.Free

				result := CompileAll(opts, []File{f})
				if result.Errors > 0 {
					continue
				}

				a := asm.New(false)
				a.SetDialect(asm.DialectMACRO)
				a.SetMacroLibraries(lib)

				if _, err := a.Assemble(strings.Join(result.MACRO, "\n") + "\n"); err != nil {
					t.Errorf("%s: %v", f.Name, err)
				}
			}
		})
	}

	wg.Wait()
}
