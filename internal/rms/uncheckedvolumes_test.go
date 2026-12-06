package rms

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// TestNoUncheckedVolumes holds RMS to Decision 4 of
// docs/planning/PHASE-148 - volumes among users.md: a volume is looked up
// for a process only through lookupVolume (reach.go), which asks whether
// the process may reach it. It scans this package's source, as
// TestNoUncheckedAccess does, and fails on a call of a Mounts field's
// Lookup in a function the list below doesn't name, and on a name in the
// list that no longer makes one. A MountTable method's own lookup (the
// ACP's, reached through a channel the disk driver checks) isn't a
// Mounts field's, and isn't counted.
func TestNoUncheckedVolumes(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}

	sort.Strings(files)

	found := map[string]bool{}

	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}

		for _, fn := range mountsLookupCallers(t, name) {
			key := name + ":" + fn
			found[key] = true

			if _, ok := checkedVolumes[key]; !ok {
				t.Errorf("%s looks a volume up without asking whether the process reaches it: use lookupVolume, or name it in checkedVolumes with the reason", key)
			}
		}
	}

	for key := range checkedVolumes {
		if !found[key] {
			t.Errorf("%s is in checkedVolumes but makes no such call: remove it", key)
		}
	}
}

// mountsLookupCallers are the functions in the Go file name that call
// Lookup on a field called Mounts (s.Mounts.Lookup, ctx.Mounts.Lookup).
func mountsLookupCallers(t *testing.T, name string) []string {
	t.Helper()

	file, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
	if err != nil {
		t.Fatal(err)
	}

	var callers []string

	for _, decl := range file.Decls {
		fd, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}

		calls := false

		ast.Inspect(fd, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}

			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Lookup" {
				return true
			}

			if field, ok := sel.X.(*ast.SelectorExpr); ok && field.Sel.Name == "Mounts" {
				calls = true
			}

			return true
		})

		if calls {
			callers = append(callers, fd.Name.Name)
		}
	}

	return callers
}

// checkedVolumes are the functions allowed the call, by file and name,
// each with why.
var checkedVolumes = map[string]string{
	"reach.go:lookupVolume":       "the check itself, Session's and Context's",
	"location.go:DefaultOnVolume": "whether SET DEFAULT is on a volume or the host: a use of the volume is checked when it is made",
}
