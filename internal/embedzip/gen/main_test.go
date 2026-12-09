package main

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/tucats/govax/internal/embedzip"
)

// TestArchivesMatchFiles builds each target's archive in memory, as gen
// does, and holds it to the files it is made from: the same names, and
// every file's bytes equal. This is what makes the tagged build serve
// what the untagged one does, though the suite runs untagged.
func TestArchivesMatchFiles(t *testing.T) {
	t.Parallel()

	skipIfTagged(t)

	for _, tg := range targets {
		t.Run(filepath.Base(tg.dir), func(t *testing.T) {
			t.Parallel()

			data, err := embedzip.Build(tg.fsys)
			if err != nil {
				t.Fatal(err)
			}

			packed := embedzip.Open(data)

			want := regularFiles(t, tg.fsys)
			got := regularFiles(t, packed)

			if len(want) == 0 {
				t.Fatal("no files")
			}

			if !equalStrings(want, got) {
				t.Fatalf("archive holds %d files, package embeds %d", len(got), len(want))
			}

			for _, name := range want {
				a, err := fs.ReadFile(tg.fsys, name)
				if err != nil {
					t.Fatal(err)
				}

				b, err := fs.ReadFile(packed, name)
				if err != nil {
					t.Fatal(err)
				}

				if !bytes.Equal(a, b) {
					t.Errorf("%s differs in the archive", name)
				}
			}
		})
	}
}

// TestTargetsComplete holds targets to the packages that have an
// embed_zip.go, both ways: a package with one but no target would be
// built without its archive, and fail to build.
func TestTargetsComplete(t *testing.T) {
	t.Parallel()

	skipIfTagged(t)

	// The test runs in internal/embedzip/gen; the packages are its
	// grandparent's children.
	matches, err := filepath.Glob(filepath.Join("..", "..", "*", "embed_zip.go"))
	if err != nil {
		t.Fatal(err)
	}

	var onDisk []string
	for _, m := range matches {
		onDisk = append(onDisk, "internal/"+filepath.Base(filepath.Dir(m)))
	}

	var listed []string
	for _, tg := range targets {
		listed = append(listed, tg.dir)

		if _, err := os.Stat(filepath.Join("..", "..", filepath.Base(tg.dir), "embed_files.go")); err != nil {
			t.Errorf("%s has no embed_files.go", tg.dir)
		}
	}

	sort.Strings(onDisk)
	sort.Strings(listed)

	if !equalStrings(onDisk, listed) {
		t.Fatalf("packages with embed_zip.go: %v; gen's targets: %v", onDisk, listed)
	}
}

// regularFiles returns the names of fsys's regular files, sorted.
func regularFiles(t *testing.T, fsys fs.FS) []string {
	t.Helper()

	var names []string

	err := fs.WalkDir(fsys, ".", func(name string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			names = append(names, name)
		}

		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	sort.Strings(names)

	return names
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}

	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}

	return true
}

// skipIfTagged skips a test in a build with the govax_zip tag, where the
// packages' file systems are already the archives.
func skipIfTagged(t *testing.T) {
	t.Helper()

	if tagged {
		t.Skip("built with the " + embedzip.Tag + " tag")
	}
}
