package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/vmserrors"
)

// TestRootName: a profile's default root is its name and "_root", each
// character that could reach another directory made "_".
func TestRootName(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct{ profile, want string }{
		{"default", "default_root"},
		{"tbprobe", "tbprobe_root"},
		{"Test-2.b", "Test-2.b_root"},
		{"../x", ".._x_root"},
		{`a\b c`, "a_b_c_root"},
		{"", "_root"},
	} {
		if got := rootName(tc.profile); got != tc.want {
			t.Errorf("rootName(%q) = %q, want %q", tc.profile, got, tc.want)
		}
	}
}

// TestRootPath: vax.root as given, "~/" the home directory and a
// relative path from the profile directory; with none, the profile's
// default root in the profile directory.
func TestRootPath(t *testing.T) {
	t.Parallel()

	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home directory")
	}

	profileDir := filepath.Join(string(filepath.Separator)+"p", ".govax")
	abs := filepath.Join(string(filepath.Separator)+"vax", "systems", "one")

	for _, tc := range []struct{ setting, profile, want string }{
		{"", "default", filepath.Join(profileDir, "default_root")},
		{"  ", "test", filepath.Join(profileDir, "test_root")},
		{abs, "test", abs},
		{abs + string(filepath.Separator), "test", abs},
		{"~/vax/root", "default", filepath.Join(home, "vax", "root")},
		{"elsewhere", "test", filepath.Join(profileDir, "elsewhere")},
	} {
		got, err := rootPath(tc.setting, profileDir, tc.profile)
		if err != nil || got != tc.want {
			t.Errorf("rootPath(%q, %q) = %q, %v; want %q", tc.setting, tc.profile, got, err, tc.want)
		}
	}
}

// TestMakeRoot: a root is made, mode 0700, with its parents, and
// announced; one that is there is used without a word; a file where it
// should be is ROOTFAIL.
func TestMakeRoot(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	profileDir := filepath.Join(dir, ".govax")
	root := filepath.Join(dir, "deep", "test_root")

	var out bytes.Buffer
	if err := makeRoot(&out, root, profileDir, nil); err != nil {
		t.Fatal(err)
	}

	want := `%GOVAX-I-ROOT, host root directory is "` + root + `"` + "\n"
	if out.String() != want {
		t.Errorf("first start said %q, want %q", out.String(), want)
	}

	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		t.Fatalf("root not made: %v", err)
	}

	if mode := info.Mode().Perm(); mode != rootDirMode {
		t.Errorf("root's mode %o, want %o", mode, rootDirMode)
	}

	out.Reset()

	if err := makeRoot(&out, root, profileDir, nil); err != nil || out.Len() != 0 {
		t.Errorf("second start: %v, said %q", err, out.String())
	}

	file := filepath.Join(dir, "file_root")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	err = makeRoot(&out, file, profileDir, nil)
	if err == nil {
		t.Fatal("a file as the root was taken")
	}

	text := err.Error()
	if !strings.Contains(text, `GOVAX-F-ROOTFAIL, host root directory "`+file+`" can't be made`) ||
		!strings.Contains(text, "-GOVAX-I-REASON, a file of that name is not a directory") {
		t.Errorf("a file as the root: %s", text)
	}
}

// TestStartupFailure: a message that stops govax is shown with its "%",
// and marked as shown so that main doesn't show it again.
func TestStartupFailure(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	err := startupFailure(&out, rootFailure("/x/y_root", vmserrors.Reason("why")))
	if !vmserrors.MessageInhibited(err) {
		t.Error("the message isn't marked as shown")
	}

	if !strings.HasPrefix(out.String(), `%GOVAX-F-ROOTFAIL, host root directory "/x/y_root" can't be made`) {
		t.Errorf("shown %q", out.String())
	}
}

// TestRootFailureHostError: a host error under ROOTFAIL is RMS's
// condition, never Go's text.
func TestRootFailureHostError(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "f"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	err := makeRoot(&bytes.Buffer{}, filepath.Join(dir, "f", "x_root"), filepath.Join(dir, "p"), nil)
	if err == nil {
		t.Fatal("a root under a file was made")
	}

	text := err.Error()
	if !strings.Contains(text, "\n-RMS-") || strings.Contains(text, "not a directory:") {
		t.Errorf("said %s", text)
	}
}
