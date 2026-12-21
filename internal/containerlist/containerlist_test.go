package containerlist

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/containerkind"
)

// writeList writes text as root's list, mode 0600.
func writeList(t *testing.T, root, text string) {
	t.Helper()

	if err := os.WriteFile(Path(root), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestLoad_none checks that a root with no list has none, and no error.
func TestLoad_none(t *testing.T) {
	t.Parallel()

	list, err := Load(t.TempDir())
	if list != nil || err != nil {
		t.Errorf("Load of a root with no list = %v, %v; want nil, nil", list, err)
	}

	if _, ok := list.Lookup("X"); ok {
		t.Error("a nil list found a name")
	}
}

// TestLoad_entries reads a list with both kinds of entry: paths from the
// root, an absolute one, and a write-locked object; names any case.
func TestLoad_entries(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	abs := filepath.Join(t.TempDir(), "ref.dsk")

	writeList(t, root, `{
		"mydata.dsk": "disks/mydata.dsk",
		"Reference": {"path": `+quote(abs)+`, "write": false},
		"scratch": {"path": "scratch.dsk", "write": true},
		"weekly": {"path": "weekly.tap", "class": "TAPE"},
		"work": {"path": "work.dsk", "class": "disk", "write": false}
	}`)

	list, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	for _, c := range []struct {
		name, path string
		locked     bool
		class      containerkind.Kind
	}{
		{"MYDATA.DSK", filepath.Join(root, "disks", "mydata.dsk"), false, containerkind.Unknown},
		{"reference", abs, true, containerkind.Unknown},
		{"Scratch", filepath.Join(root, "scratch.dsk"), false, containerkind.Unknown},
		{"WEEKLY", filepath.Join(root, "weekly.tap"), false, containerkind.Tape},
		{"work", filepath.Join(root, "work.dsk"), true, containerkind.Disk},
	} {
		e, ok := list.Lookup(c.name)
		if !ok || e.Path != c.path || e.WriteLocked != c.locked || e.Class != c.class {
			t.Errorf("Lookup(%q) = %+v, %v; want path %s, write-locked %v, class %v",
				c.name, e, ok, c.path, c.locked, c.class)
		}
	}

	if _, ok := list.Lookup("other"); ok {
		t.Error("Lookup found a name the list hasn't")
	}

	var names []string
	for _, e := range list.Entries() {
		names = append(names, e.Name)
	}

	if got := strings.Join(names, ","); got != "mydata.dsk,Reference,scratch,weekly,work" {
		t.Errorf("Entries' names = %s, want the file's order", got)
	}
}

// quote is s as a JSON string.
func quote(s string) string {
	return `"` + strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), `"`, `\"`) + `"`
}

// TestLoad_failsClosed checks every list Load refuses, each with an
// *Error saying why.
func TestLoad_failsClosed(t *testing.T) {
	t.Parallel()

	for _, c := range []struct{ name, text, reason string }{
		{"empty", ``, "not a JSON object"},
		{"array", `["a.dsk"]`, "not a JSON object"},
		{"string", `"a.dsk"`, "not a JSON object"},
		{"unclosed", `{"a": "a.dsk"`, "not valid JSON"},
		{"trailing", `{"a": "a.dsk"} {}`, "more after the object"},
		{"twice", `{"a": "a.dsk", "a": "b.dsk"}`, "name the same container"},
		{"twice in case", `{"Data": "a.dsk", "DATA": "b.dsk"}`, "name the same container"},
		{"empty name", `{"": "a.dsk"}`, "a name is empty"},
		{"blank name", `{" a": "a.dsk"}`, "begins or ends with a blank"},
		{"control", `{"a\u0007": "a.dsk"}`, "control character"},
		{"number", `{"a": 3}`, "a path or an object"},
		{"null", `{"a": null}`, "a path or an object"},
		{"empty path", `{"a": ""}`, "the path is empty"},
		{"no path", `{"a": {"write": false}}`, "no path"},
		{"unknown field", `{"a": {"path": "a.dsk", "owner": "x"}}`, "unknown field"},
		{"write not bool", `{"a": {"path": "a.dsk", "write": "no"}}`, "cannot unmarshal"},
		{"unknown class", `{"a": {"path": "a.dsk", "class": "reel"}}`, `class "reel" is not`},
		{"empty class", `{"a": {"path": "a.dsk", "class": ""}}`, `class "" is not`},
		{"class not string", `{"a": {"path": "a.dsk", "class": 1}}`, "cannot unmarshal"},
	} {
		root := t.TempDir()
		writeList(t, root, c.text)

		list, err := Load(root)

		var listErr *Error
		if list != nil || !errors.As(err, &listErr) || !strings.Contains(listErr.Reason, c.reason) {
			t.Errorf("%s: Load = %v, %v; want an *Error saying %q", c.name, list, err, c.reason)
		}
	}
}

// TestLoad_modes checks that a list another host account may write is
// refused, as is a directory in its place.
func TestLoad_modes(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "windows" {
		t.Skip("Windows' permissions aren't modes")
	}

	for _, mode := range []os.FileMode{0o620, 0o602, 0o666} {
		root := t.TempDir()
		writeList(t, root, `{"a": "a.dsk"}`)

		if err := os.Chmod(Path(root), mode); err != nil {
			t.Fatal(err)
		}

		var listErr *Error
		if _, err := Load(root); !errors.As(err, &listErr) || !strings.Contains(listErr.Reason, "other host accounts") {
			t.Errorf("mode %04o: Load = %v, want an *Error about other accounts", mode, err)
		}
	}

	root := t.TempDir()
	if err := os.Mkdir(Path(root), 0o700); err != nil {
		t.Fatal(err)
	}

	if _, err := Load(root); err == nil {
		t.Error("Load of a directory called containers.json succeeded")
	}
}

// TestNameOf checks that a container is named by the list by its
// identity, through a different path, and keeps its entry's class.
func TestNameOf(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	disk := filepath.Join(root, "data.dsk")

	if err := os.WriteFile(disk, make([]byte, 512), 0o600); err != nil {
		t.Fatal(err)
	}

	writeList(t, root, `{"Data": {"path": "data.dsk", "class": "disk"}}`)

	list, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}

	other := filepath.Join(root, ".", "sub", "..", "data.dsk")
	if err := os.Mkdir(filepath.Join(root, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}

	if name, ok := list.NameOf(other); !ok || name != "Data" {
		t.Errorf("NameOf = %q, %v; want Data", name, ok)
	}

	if e, ok := list.EntryOf(other); !ok || e.Class != containerkind.Disk {
		t.Errorf("EntryOf = %+v, %v; want Data's entry, class disk", e, ok)
	}

	if _, ok := list.NameOf(filepath.Join(root, "containers.json")); ok {
		t.Error("NameOf named a file the list hasn't")
	}
}
