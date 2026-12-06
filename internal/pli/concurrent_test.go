package pli

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/tucats/govax/internal/asm"
)

// concurrentFiles is how many of the corpus's programs each of
// TestConcurrentCompiles's compiles takes.
const concurrentFiles = 12

// TestConcurrentCompiles compiles and assembles programs of the corpus on
// two goroutines at once. A DCL command's compile runs on a goroutine of its
// own while the machine goes on (docs/planning/PHASE-146 - commands in
// Go.md, Decision 3), so two users' compiles can run together: under go test
// -race, this finds any state the compiler or MACRO share between them.
func TestConcurrentCompiles(t *testing.T) {
	t.Parallel()

	names, err := filepath.Glob(filepath.Join("..", "..", "testdata", "pli", "*.pli"))
	if err != nil || len(names) < concurrentFiles {
		t.Fatalf("the corpus: %v (%d files)", err, len(names))
	}

	names = names[:concurrentFiles]

	var files []File

	for _, name := range names {
		text, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}

		stem := strings.ToUpper(strings.TrimSuffix(filepath.Base(name), ".pli"))
		files = append(files, File{Spec: name, Name: stem, Lines: strings.Split(strings.TrimRight(string(text), "\n"), "\n")})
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

				result := Compile(Options{Version: "1.0-1", Compiled: fixed, CommandLine: "PLI " + f.Name, Optimize: true}, []File{f})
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
