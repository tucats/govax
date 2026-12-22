package tapehost

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestOnlyCommandLine checks that only cmd/govax imports tapehost: it
// opens the host files that the host user names on govax's command line,
// without asking the host gate that a VAX process's file access asks
// (corevms's TestNoUncheckedHostAccess names it with that reason), so no
// package that a VAX process runs may reach it.
func TestOnlyCommandLine(t *testing.T) {
	t.Parallel()

	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}

	own, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}

	const self = "github.com/tucats/govax/internal/tapehost"

	allowed := filepath.Join(root, "cmd", "govax")
	files := 0
	fset := token.NewFileSet()

	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() {
			switch name := d.Name(); {
			case path == root:
			case name == "reference" && filepath.Dir(path) == root, name == "testdata", strings.HasPrefix(name, "."):
				return filepath.SkipDir
			}

			return nil
		}

		dir := filepath.Dir(path)
		// A test may: it checks govax from outside, and isn't in govax.
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") || dir == own || dir == allowed {
			return nil
		}

		f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}

		files++

		for _, imp := range f.Imports {
			if name, _ := strconv.Unquote(imp.Path.Value); name == self {
				rel, _ := filepath.Rel(root, path)
				t.Errorf("%s imports tapehost: only cmd/govax may", rel)
			}
		}

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// The walk found the module, not an empty directory.
	if files < 100 {
		t.Fatalf("only %d Go files found under %s", files, root)
	}
}
