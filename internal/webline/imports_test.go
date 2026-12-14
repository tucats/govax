package webline

import (
	"errors"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// onlyHere are the packages only webline may import
// (docs/planning/PHASE-179 - web terminal plan and server.md, Decision
// 1): the HTTP server and TLS, which a security review reads in one
// place, and whose size in the binary is counted once.
var onlyHere = []string{"net/http", "crypto/tls"}

// TestOnlyImporter checks that no Go file of the module outside this
// package imports net/http or crypto/tls (or a package under them). A
// test elsewhere may: it is a client, testing govax from outside, and is
// not in govax. So may a module of its own within the tree
// (tools/odscheck), which isn't govax's, and the browser harness
// (internal/browsertest, whose Safari driver is a WebDriver client), a
// test's package that no package of govax imports (its
// TestNotInGovax).
func TestOnlyImporter(t *testing.T) {
	t.Parallel()

	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}

	own, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}

	harness := filepath.Join(root, "internal", "browsertest")

	files := 0
	fset := token.NewFileSet()

	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() {
			// The C reference, the fixtures, hidden directories, and
			// modules of their own hold no govax Go code.
			switch name := d.Name(); {
			case path == root:
			case name == "reference" && filepath.Dir(path) == root, name == "testdata", strings.HasPrefix(name, "."):
				return filepath.SkipDir
			case fileExists(filepath.Join(path, "go.mod")):
				return filepath.SkipDir
			}

			return nil
		}

		if !strings.HasSuffix(path, ".go") || filepath.Dir(path) == own || filepath.Dir(path) == harness ||
			strings.HasSuffix(path, "_test.go") {
			return nil
		}

		f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}

		files++

		for _, imp := range f.Imports {
			name, _ := strconv.Unquote(imp.Path.Value)

			for _, p := range onlyHere {
				if name == p || strings.HasPrefix(name, p+"/") {
					rel, _ := filepath.Rel(root, path)
					t.Errorf("%s imports %s: only internal/webline may", rel, name)
				}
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

// fileExists reports whether path names a file.
func fileExists(path string) bool {
	_, err := os.Stat(path)

	return !errors.Is(err, fs.ErrNotExist)
}
