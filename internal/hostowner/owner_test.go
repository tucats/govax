package hostowner

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestOther: a file this test makes is this account's, and another
// account's by any other user id, where the host tells owners at all.
func TestOther(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}

	user, known := User()
	if !known {
		if _, other := Other(info, 0); other {
			t.Error("a host with no user ids told of another account's file")
		}

		return
	}

	if owner, other := Other(info, user); other || owner != user {
		t.Errorf("the test's own file: owner %d, another's %v; the test runs as %d", owner, other, user)
	}

	if owner, other := Other(info, user+1); !other || owner != user {
		t.Errorf("as user %d: owner %d, another's %v", user+1, owner, other)
	}
}

// TestLeaf: the package imports nothing of govax, in any host's files.
func TestLeaf(t *testing.T) {
	t.Parallel()

	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}

	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}

		f, err := parser.ParseFile(token.NewFileSet(), e.Name(), nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}

		for _, imp := range f.Imports {
			if strings.Contains(imp.Path.Value, "tucats/") {
				t.Errorf("%s imports %s", e.Name(), imp.Path.Value)
			}
		}
	}
}
