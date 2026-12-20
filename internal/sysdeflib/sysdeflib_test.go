package sysdeflib

import (
	"bytes"
	"testing"
	"time"

	"github.com/tucats/govax/internal/buildver"
	ftnsysdef "github.com/tucats/govax/internal/fortran/sysdef"
	"github.com/tucats/govax/internal/lbr"
	plisysdef "github.com/tucats/govax/internal/pli/sysdef"
)

// libraries pairs each committed library with what builds it.
var libraries = []struct {
	file  string
	build func(when time.Time, version string) ([]byte, error)
	when  time.Time
	names func() []string
}{
	{FortranFile, ftnsysdef.Library, ftnsysdef.LibraryTime, ftnsysdef.Names},
	{PLIFile, plisysdef.Library, plisysdef.LibraryTime, plisysdef.Names},
}

// TestCommittedLibraries checks that each committed library is what its
// modules build, at the fixed time and with the version the library
// names (buildver.Committed), so a new govax build breaks nothing: run
// "go generate ./internal/sysdeflib" after changing the modules, or the
// librarian.
func TestCommittedLibraries(t *testing.T) {
	t.Parallel()

	for _, l := range libraries {
		t.Run(l.file, func(t *testing.T) {
			t.Parallel()

			committed, err := Read(l.file)
			if err != nil {
				t.Fatal(err)
			}

			built, err := buildver.Committed(committed, func(version string) ([]byte, error) {
				return l.build(l.when, version)
			})
			if err != nil {
				t.Fatal(err)
			}

			if !bytes.Equal(built, committed) {
				t.Errorf("internal/sysdeflib/%s (%d bytes) isn't what its modules build (%d bytes): run go generate ./internal/sysdeflib",
					l.file, len(committed), len(built))
			}
		})
	}
}

// TestLibrariesShape checks that each library is a text library holding
// every module, made at the fixed time, and that it names a govax build.
func TestLibrariesShape(t *testing.T) {
	t.Parallel()

	for _, l := range libraries {
		t.Run(l.file, func(t *testing.T) {
			t.Parallel()

			data, err := Read(l.file)
			if err != nil {
				t.Fatal(err)
			}

			lib, err := lbr.Open(data)
			if err != nil {
				t.Fatal(err)
			}

			if lib.Type != lbr.TypeText {
				t.Errorf("a %s library, want a text library", lib.Type)
			}

			if v := buildver.FromLibrary(data); v == "" {
				t.Errorf("librarian %q names no govax build", lib.Librarian)
			}

			for _, name := range l.names() {
				if _, ok := lib.Lookup(name); !ok {
					t.Errorf("module %s missing", name)
				}
			}
		})
	}
}
