package hostpath

import (
	"errors"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeHost is a host with the given rules, its user's home home, and
// one other user, ann, at /home/ann (C:\Users\ann on Windows).
func fakeHost(goos, home string) host {
	return host{
		goos: goos,
		home: func() (string, error) {
			if home == "" {
				return "", errors.New("$HOME is not defined")
			}

			return home, nil
		},
		lookup: func(name string) (string, error) {
			if name != "ann" {
				return "", errors.New("unknown user " + name)
			}

			if goos == "windows" {
				return `C:\Users\ann`, nil
			}

			return "/home/ann", nil
		},
	}
}

// TestExpand: "~" and "~/..." are the home directory on every host,
// "~\..." too on Windows, and "~name/..." another user's on macOS and
// Linux; anything else is left alone.
func TestExpand(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		goos, path, want string
	}{
		{"darwin", "~", "/Users/me"},
		{"darwin", "~/", "/Users/me"},
		{"darwin", "~/reel.tap", "/Users/me/reel.tap"},
		{"darwin", "~//a/b.dsk", "/Users/me/a/b.dsk"},
		{"darwin", "~ann/x.tap", "/home/ann/x.tap"},
		{"darwin", "~ann", "/home/ann"},
		{"darwin", `~\x`, `~\x`}, // "\" is neither a separator here nor in a user's name
		{"darwin", "a/~/b", "a/~/b"},
		{"darwin", "/tmp/~x", "/tmp/~x"},
		{"darwin", "", ""},
		{"darwin", "~$X/y", "~$X/y"}, // not a user's name
		{"linux", "~/work.dsk", "/home/me/work.dsk"},
		{"linux", "~ann/work.dsk", "/home/ann/work.dsk"},
		{"windows", "~", `C:\Users\me`},
		{"windows", `~\work.dsk`, `C:\Users\me\work.dsk`},
		{"windows", "~/a/work.dsk", `C:\Users\me\a\work.dsk`},
		{"windows", `~ann\x`, `~ann\x`}, // no ~name on Windows
		{"windows", `C:\PROGRA~1\x`, `C:\PROGRA~1\x`},
	} {
		home := "/Users/me"
		switch c.goos {
		case "linux":
			home = "/home/me"
		case "windows":
			home = `C:\Users\me`
		}

		got, err := fakeHost(c.goos, home).expand(c.path)
		if err != nil || got != c.want {
			t.Errorf("%s: Expand(%q) = %q, %v; want %q", c.goos, c.path, got, err, c.want)
		}
	}
}

// TestExpandErrors: a home that can't be found is an *Error naming the
// path and the user.
func TestExpandErrors(t *testing.T) {
	t.Parallel()

	var e *Error

	if _, err := fakeHost("linux", "").expand("~/x"); !errors.As(err, &e) || e.User != "" || e.Path != "~/x" {
		t.Errorf("no $HOME: %v", err)
	}

	if _, err := fakeHost("linux", "/home/me").expand("~bob/x"); !errors.As(err, &e) || e.User != "bob" ||
		!strings.Contains(err.Error(), "user bob") {
		t.Errorf("an unknown user: %v", err)
	}
}

// TestFrom: "~" paths are their homes, relative paths are from the
// directory, absolute paths themselves, and with no directory a
// relative path is left alone.
func TestFrom(t *testing.T) {
	t.Parallel()

	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home directory")
	}

	root := t.TempDir()

	for _, c := range []struct{ dir, path, want string }{
		{root, "~/a.dsk", filepath.Join(home, "a.dsk")},
		{root, "a.dsk", filepath.Join(root, "a.dsk")},
		{root, filepath.Join(root, "x", "b.dsk"), filepath.Join(root, "x", "b.dsk")},
		{"", "a.dsk", "a.dsk"},
		{root, "", ""},
	} {
		got, err := From(c.dir, c.path)
		if err != nil || got != c.want {
			t.Errorf("From(%q, %q) = %q, %v; want %q", c.dir, c.path, got, err, c.want)
		}
	}
}

// TestExpandArgs: an argument that is a "~" path, and an option's value
// after "=" that is one, are expanded; nothing else changes.
func TestExpandArgs(t *testing.T) {
	t.Parallel()

	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home directory")
	}

	in := []string{"govax", "probe", "--output=~/run.capture", "~/probes/ans199", "--case", "S00", "--attach=MUA0:~/x", "notes~", "-x=~"}
	want := []string{"govax", "probe", "--output=" + filepath.Join(home, "run.capture"), filepath.Join(home, "probes", "ans199"),
		"--case", "S00", "--attach=MUA0:~/x", "notes~", "-x=" + home}

	got := ExpandArgs(in)
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("argument %d: %q, want %q", i, got[i], want[i])
		}
	}

	if in[2] != "--output=~/run.capture" {
		t.Error("ExpandArgs changed its argument")
	}
}

// TestLeaf: the package imports nothing of govax's.
func TestLeaf(t *testing.T) {
	t.Parallel()

	files, _ := filepath.Glob("*.go")
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}

		f, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}

		for _, imp := range f.Imports {
			if strings.Contains(imp.Path.Value, "tucats/govax") {
				t.Errorf("%s imports %s", name, imp.Path.Value)
			}
		}
	}
}
