package rtlimage

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"strconv"
	"strings"
	"testing"
)

// TestLeaf: the package imports nothing of govax's but embedzip (which
// only its compressed build uses), so the locator and the system volume
// can read the images without the libraries' Go routines.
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
			p, _ := strconv.Unquote(imp.Path.Value)
			if strings.HasPrefix(p, "github.com/tucats/govax/") && p != "github.com/tucats/govax/internal/embedzip" {
				t.Errorf("%s imports %s", e.Name(), p)
			}
		}
	}
}

// TestNoSuchLibrary: Find and Image know only the libraries listed.
func TestNoSuchLibrary(t *testing.T) {
	t.Parallel()

	if _, ok := Find("FORRTL"); ok {
		t.Error("Find(FORRTL) found a library")
	}

	if _, ok := Image("FORRTL"); ok {
		t.Error("Image(FORRTL) found an image")
	}
}

// TestMacrosDefined: RTLSHIM.MAR defines every macro its own comments
// list, so a source using one finds it.
func TestMacrosDefined(t *testing.T) {
	t.Parallel()

	data, err := fs.ReadFile(Files, path.Join(SourceDir, MacroSource))
	if err != nil {
		t.Fatal(err)
	}

	text := string(data)

	for _, name := range []string{
		"$RTLDEF", "$RTL_LIBRARY", "$RTL_VECTOR", "$RTL_AT", "$RTL_CALL", "$RTL_CALL_PLAIN", "$RTL_JSB", "$RTL_BRW",
		"$RTL_SPARE", "$RTL_DATA", "$RTL_ALIAS", "$RTL_ENTRY_ALIAS", "$RTL_FILL", "$RTL_CODE", "$RTL_SHIM", "$RTL_SHIM_R0",
		"$RTL_JSB_SHIM", "$RTL_SPARE_SHIM", "$RTL_SHIM_SIGNAL", "$RTL_JSB_SHIM_SIGNAL",
	} {
		if !strings.Contains(text, "\t.MACRO\t"+name+"\t") && !strings.Contains(text, "\t.MACRO\t"+name+"\n") {
			t.Errorf("%s isn't defined in %s", name, MacroSource)
		}
	}
}
