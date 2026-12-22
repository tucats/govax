package tapehost

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// testdata is the repository's testdata directory.
var testdata = filepath.Join("..", "..", "testdata")

// TestBuildAndRead: a tape built from a text file and a binary one, then
// opened again, listed, and its files extracted: the text as its lines,
// the binary as its bytes padded to 512-byte records, each named as COPY
// names a file it copies to a host directory, NAME.TYPE in upper case.
func TestBuildAndRead(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	text := filepath.Join(dir, "notes.txt")
	bin := filepath.Join(dir, "data.bin")

	if err := os.WriteFile(text, []byte("first line\nsecond line\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	data := bytes.Repeat([]byte{1, 2, 3}, 300)
	if err := os.WriteFile(bin, data, 0o600); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(dir, "new.tap")

	r, err := Build(path, "host01", false)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := r.Add(text, false); err != nil {
		t.Fatalf("Add(text): %v", err)
	}

	if _, err := r.Add(bin, true); err != nil {
		t.Fatalf("Add(binary): %v", err)
	}

	if err := r.Close(); err != nil {
		t.Fatal(err)
	}

	if _, err := Build(path, "HOST01", false); err == nil {
		t.Error("Build over an existing file without replace succeeded")
	}

	r, err = Open(path, false)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = r.Close() }()

	if r.Label() != "HOST01" {
		t.Errorf("Label() = %q, want HOST01", r.Label())
	}

	list, err := r.Directory(false)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(list, "NOTES.TXT;1") || !strings.Contains(list, "DATA.BIN;1") {
		t.Errorf("Directory:\n%s", list)
	}

	out := t.TempDir()
	if _, err := r.Extract("*.*", out); err != nil {
		t.Fatal(err)
	}

	if got, _ := os.ReadFile(filepath.Join(out, "NOTES.TXT")); string(got) != "first line\nsecond line\n" {
		t.Errorf("notes.txt extracted as %q", got)
	}

	want := append(append([]byte{}, data...), make([]byte, 1024-len(data))...)
	if got, _ := os.ReadFile(filepath.Join(out, "DATA.BIN")); !bytes.Equal(got, want) {
		t.Errorf("data.bin extracted as %d bytes, want %d", len(got), len(want))
	}

	// A directory that doesn't exist is created; a file isn't one.
	deeper := filepath.Join(out, "new", "dir")
	if _, err := r.Extract("NOTES.TXT", deeper); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(filepath.Join(deeper, "NOTES.TXT")); err != nil {
		t.Errorf("NOTES.TXT not extracted to a new directory: %v", err)
	}

	if _, err := r.Extract("NOTES.TXT", filepath.Join(out, "DATA.BIN")); err == nil || !strings.Contains(err.Error(), "is not a directory") {
		t.Errorf("Extract to a file: %v", err)
	}
}

// TestReadVMSTape: a tape VMS 7.1 wrote (testdata/tp197's FILES, six
// files COPY wrote, F01) read on the host: its files listed, and
// TP197T.TXT extracted as the file the probe sent.
func TestReadVMSTape(t *testing.T) {
	t.Parallel()

	src, err := os.ReadFile(filepath.Join(testdata, "tp197", "vax", "files.tap"))
	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(t.TempDir(), "files.tap")
	if err := os.WriteFile(path, src, 0o600); err != nil {
		t.Fatal(err)
	}

	r, err := Open(path, false)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = r.Close() }()

	if r.Label() != "FILES1" {
		t.Errorf("Label() = %q, want FILES1", r.Label())
	}

	list, err := r.Directory(false)
	if err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"TP197T.TXT;1", "TP197V.TXT;1", "TP197B.BIN;1", "TPVAL.OBJ;1", "TPVAL.EXE;1", "TP197_A_LONGER_NAME.TXT;1"} {
		if !strings.Contains(list, name) {
			t.Errorf("Directory has no %s:\n%s", name, list)
		}
	}

	out := t.TempDir()
	if _, err := r.Extract("TP197T.TXT", out); err != nil {
		t.Fatal(err)
	}

	want, _ := os.ReadFile(filepath.Join(testdata, "tp197", "TP197T.TXT"))
	got, _ := os.ReadFile(filepath.Join(out, "TP197T.TXT"))

	if !bytes.Equal(bytes.ReplaceAll(want, []byte("\r\n"), []byte("\n")), got) {
		t.Errorf("TP197T.TXT extracted as\n%q\nwant\n%q", got, want)
	}
}

// TestOpenBlank: a blank reel has no volume label.
func TestOpenBlank(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "blank.tap")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := Open(path, false); !errors.Is(err, ErrNotLabeled) {
		t.Errorf("Open(blank) = %v, want ErrNotLabeled", err)
	}
}
