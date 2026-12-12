package hfs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSharing(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := write(t, dir, "s.txt", "keep\n")
	c := &Context{Openers: &Openers{}}

	r1 := open(t, c, path, ModeRead, Options{})
	r2 := open(t, c, path, ModeRead, Options{})

	// A writer in place is kept out by the readers, and truncates nothing.
	_, err := c.Open(path, ModeWrite, Options{Direct: true})
	wantStatus(t, "a direct writer with readers", err, StatusFLK)

	if got := contents(t, path); got != "keep\n" {
		t.Errorf("after the refused open, %q", got)
	}

	_ = r1.Close()
	_ = r2.Close()

	if n := c.Openers.Count(); n != 0 {
		t.Errorf("%d files with openers after the closes", n)
	}

	// A writer keeps out a reader, unless it shares reading.
	w := open(t, c, path, ModeAppend, Options{})
	_, err = c.Open(path, ModeRead, Options{})
	wantStatus(t, "a reader with a writer", err, StatusFLK)
	_ = w.Close()

	w = open(t, c, path, ModeAppend, Options{Share: OpGet, ShareGiven: true})
	r := open(t, c, path, ModeRead, Options{Share: OpGet | OpPut, ShareGiven: true})

	_ = r.Close()
	_ = w.Close()

	// The same file by another path is the same file.
	link := filepath.Join(dir, "link.txt")
	if err := os.Link(path, link); err == nil {
		w = open(t, c, path, ModeUpdate, Options{})
		_, err = c.Open(link, ModeRead, Options{})
		wantStatus(t, "a reader by another name", err, StatusFLK)
		_ = w.Close()
	}
}

func TestDeleteAndRename(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := write(t, dir, "a.txt", "a\n")
	c := &Context{Openers: &Openers{}}

	// A file a writer has open stays.
	w := open(t, c, path, ModeAppend, Options{})
	wantStatus(t, "delete with a writer", c.Delete(path), StatusFLK)
	wantStatus(t, "rename with a writer", c.Rename(path, filepath.Join(dir, "b.txt"), false), StatusFLK)
	_ = w.Close()

	// One only read is deleted, and its reader keeps reading.
	r := open(t, c, path, ModeRead, Options{})
	if err := c.Delete(path); err != nil {
		t.Fatalf("delete with a reader: %v", err)
	}

	if got := records(t, r); len(got) != 1 || got[0] != "a" {
		t.Errorf("the reader of a deleted file reads %q", got)
	}

	_ = r.Close()

	wantStatus(t, "delete of a missing file", c.Delete(path), StatusFNF)

	// Rename: over a file only when asked.
	one := write(t, dir, "one.txt", "1\n")
	two := write(t, dir, "two.txt", "2\n")
	wantStatus(t, "rename over a file", c.Rename(one, two, false), StatusFEX)

	if err := c.Rename(one, two, true); err != nil {
		t.Fatal(err)
	}

	if got := contents(t, two); got != "1\n" {
		t.Errorf("after the rename, %q", got)
	}

	// Directories.
	sub := filepath.Join(dir, "sub", "deeper")

	created, err := c.CreateDirectory(sub)
	if err != nil || !created {
		t.Fatalf("CreateDirectory: %v, %v", created, err)
	}

	if created, err = c.CreateDirectory(sub); err != nil || created {
		t.Errorf("CreateDirectory again: %v, %v; want it there", created, err)
	}

	_, err = c.CreateDirectory(two)
	wantStatus(t, "CreateDirectory of a file", err, StatusFEX)

	wantStatus(t, "Delete of a directory", c.Delete(sub), StatusIsDir)
	wantStatus(t, "DeleteDirectory of a file", c.DeleteDirectory(two), StatusDNF)
	wantStatus(t, "DeleteDirectory not empty", c.DeleteDirectory(filepath.Join(dir, "sub")), StatusDirNotEmpty)

	if err := c.DeleteDirectory(sub); err != nil {
		t.Errorf("DeleteDirectory: %v", err)
	}

	denied := &Context{MayUse: func() bool { return false }}
	wantStatus(t, "delete without the privilege", denied.Delete(two), StatusPRV)
	wantStatus(t, "rename without the privilege", denied.Rename(two, one, false), StatusPRV)
	_, err = denied.CreateDirectory(sub)
	wantStatus(t, "create without the privilege", err, StatusPRV)
	_, err = denied.Stat(two)
	wantStatus(t, "stat without the privilege", err, StatusPRV)
	_, err = denied.Search(two)
	wantStatus(t, "search without the privilege", err, StatusPRV)
}

func TestStat(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := write(t, dir, "s.dat", strings.Repeat("x", BlockSize+1))
	c := &Context{}

	a, err := c.Stat(path)
	if err != nil || a.Size != BlockSize+1 || a.Blocks() != 2 || a.Directory || a.Revised.IsZero() {
		t.Errorf("Stat: %+v, %v", a, err)
	}

	if a, err = c.Stat(dir); err != nil || !a.Directory {
		t.Errorf("Stat of a directory: %+v, %v", a, err)
	}

	_, err = c.Stat(filepath.Join(dir, "none"))
	wantStatus(t, "Stat of a missing file", err, StatusFNF)
}

func TestSearch(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	for _, n := range []string{"b.txt", "a.txt", "ab.txt", "c.dat", ".hidden.txt"} {
		write(t, dir, n, "")
	}

	c := &Context{}
	in := func(n string) string { return filepath.Join(dir, n) }

	cases := []struct {
		pattern string
		want    []string
		status  uint32
	}{
		{"*.txt", []string{"a.txt", "ab.txt", "b.txt"}, StatusNormal},
		{"%.txt", []string{"a.txt", "b.txt"}, StatusNormal},
		{"a?.txt", []string{"ab.txt"}, StatusNormal},
		{".*", []string{".hidden.txt"}, StatusNormal},
		{"c.dat", []string{"c.dat"}, StatusNormal},
		{"*.none", nil, StatusFNF},
		{"none.txt", nil, StatusFNF},
	}

	for _, tc := range cases {
		got, err := c.Search(in(tc.pattern))
		wantStatus(t, "Search "+tc.pattern, err, tc.status)

		var names []string
		for _, g := range got {
			names = append(names, filepath.Base(g))
		}

		if strings.Join(names, ",") != strings.Join(tc.want, ",") {
			t.Errorf("Search %s: %q, want %q", tc.pattern, names, tc.want)
		}
	}

	_, err := c.Search(filepath.Join(dir, "nodir", "*.txt"))
	wantStatus(t, "a missing directory", err, StatusDNF)

	_, err = c.Search(filepath.Join(dir, "*", "a.txt"))
	wantStatus(t, "a wildcard directory", err, StatusFNM)
}

func TestMatchWild(t *testing.T) {
	t.Parallel()

	cases := []struct {
		pattern, name string
		fold, want    bool
	}{
		{"*", "", false, true},
		{"*", "anything", false, true},
		{"a*b*c", "aXXbYYc", false, true},
		{"a*b*c", "aXXbYY", false, false},
		{"*.TXT", "notes.txt", true, true},
		{"*.TXT", "notes.txt", false, false},
		{"%%", "ab", false, true},
		{"%%", "abc", false, false},
		{"a?c", "abc", false, true},
		{"[x]", "[x]", false, true},
		{"**a", "ba", false, true},
	}

	for _, tc := range cases {
		if got := MatchWild(tc.pattern, tc.name, tc.fold); got != tc.want {
			t.Errorf("MatchWild(%q, %q, %v) = %v", tc.pattern, tc.name, tc.fold, got)
		}
	}
}

// TestFromRoot: a configured host path's "~/" is the home directory, a
// relative path is from the root (or, with none, left as it is), and an
// absolute path is itself.
func TestFromRoot(t *testing.T) {
	t.Parallel()

	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home directory")
	}

	root := filepath.Join(string(filepath.Separator)+"r", "test_root")
	abs := filepath.Join(string(filepath.Separator)+"vax", "q.json")

	for _, tc := range []struct{ root, path, want string }{
		{root, "qman.json", filepath.Join(root, "qman.json")},
		{root, "disks/work.dsk", filepath.Join(root, "disks", "work.dsk")},
		{root, abs, abs},
		{root, "~/vax/work.dsk", filepath.Join(home, "vax", "work.dsk")},
		{root, "~", home},
		{root, "", ""},
		{"", "qman.json", "qman.json"},
	} {
		got, err := FromRoot(tc.root, tc.path)
		if err != nil || got != tc.want {
			t.Errorf("FromRoot(%q, %q) = %q, %v; want %q", tc.root, tc.path, got, err, tc.want)
		}
	}
}
