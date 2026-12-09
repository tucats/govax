package embedzip

import (
	"bytes"
	"io/fs"
	"testing"
	"testing/fstest"
)

// sample is a small file system shaped like the packages' own: files at
// the top and in nested directories.
var sample = fstest.MapFS{
	"console.dcl":         {Data: []byte("DEFINE VERB COPY\n")},
	"help/copy.hlp":       {Data: bytes.Repeat([]byte("1 COPY\n  Copies files.\n"), 200)},
	"help/show.hlp":       {Data: []byte("1 SHOW\n")},
	"examples/cli/a.pli":  {Data: []byte("A: PROC; END;\n")},
	"empty.txt":           {Data: nil},
	"src/fcalc/fcmod.f90": {Data: []byte("MODULE FCMOD\nEND MODULE\n")},
}

// TestRoundTrip holds an archive's members to the files it was built
// from, and checks that the file system Open serves passes the standard
// library's own checks (directories, ReadDir, Stat, ...).
func TestRoundTrip(t *testing.T) {
	t.Parallel()

	data, err := Build(sample)
	if err != nil {
		t.Fatal(err)
	}

	fsys := Open(data)

	var names []string
	for name := range sample {
		names = append(names, name)
	}

	if err := fstest.TestFS(fsys, names...); err != nil {
		t.Fatal(err)
	}

	for name, f := range sample {
		got, err := fs.ReadFile(fsys, name)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		if !bytes.Equal(got, f.Data) {
			t.Errorf("%s: archive holds %d bytes, file has %d", name, len(got), len(f.Data))
		}
	}
}

// TestDeterministic checks that building twice gives the same bytes, so
// an archive changes only when a file does.
func TestDeterministic(t *testing.T) {
	t.Parallel()

	a, err := Build(sample)
	if err != nil {
		t.Fatal(err)
	}

	b, err := Build(sample)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(a, b) {
		t.Fatal("two builds of the same files differ")
	}
}

// TestCompresses checks that a repetitive file is stored compressed.
func TestCompresses(t *testing.T) {
	t.Parallel()

	data, err := Build(fstest.MapFS{"big.txt": {Data: bytes.Repeat([]byte("ABCDEFGH"), 10000)}})
	if err != nil {
		t.Fatal(err)
	}

	if len(data) > 2000 {
		t.Fatalf("80,000 repetitive bytes archived in %d", len(data))
	}
}
