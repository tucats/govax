package sshline

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// sshPackage is the package only sshline may import
// (docs/planning/PHASE-147 - SSH.md, Decision 1), with its subpackages.
const sshPackage = "golang.org/x/crypto/ssh"

// TestOnlyImporter checks that no Go file of the module outside this
// package imports the ssh package: the network's protocol stays in one
// place, which a security review can read whole. A test elsewhere may:
// it is a client, testing govax from outside, and is not in govax.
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

	files := 0
	fset := token.NewFileSet()

	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() {
			// The C reference, the fixtures, and hidden directories hold no
			// govax Go code.
			switch name := d.Name(); {
			case path == root:
			case name == "reference" && filepath.Dir(path) == root, name == "testdata", strings.HasPrefix(name, "."):
				return filepath.SkipDir
			}

			return nil
		}

		if !strings.HasSuffix(path, ".go") || filepath.Dir(path) == own || strings.HasSuffix(path, "_test.go") {
			return nil
		}

		f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}

		files++

		for _, imp := range f.Imports {
			name, _ := strconv.Unquote(imp.Path.Value)
			if name == sshPackage || strings.HasPrefix(name, sshPackage+"/") {
				rel, _ := filepath.Rel(root, path)
				t.Errorf("%s imports %s: only internal/sshline may", rel, name)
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
