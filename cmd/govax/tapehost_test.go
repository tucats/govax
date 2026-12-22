package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestTapeBuildFilesExtract: build makes a labeled tape of host files,
// add puts another at its end, files lists them, and extract copies them
// back, all of them or those --select names, the text as it was.
func TestTapeBuildFilesExtract(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	notes := filepath.Join(dir, "notes.txt")
	more := filepath.Join(dir, "more.dat")
	tape := filepath.Join(dir, "week.tap")

	if err := os.WriteFile(notes, []byte("one\ntwo\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(more, []byte("three\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := tapeBuild([]string{tape, "week1", notes}, false, false, &out); err != nil {
		t.Fatal(err)
	}

	if got := out.String(); !strings.Contains(got, "volume WEEK1 initialized") || !strings.Contains(got, "copied to MUA0:[]NOTES.TXT;1") {
		t.Errorf("build:\n%s", got)
	}

	if info, err := os.Stat(tape); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("the tape: %v %v", info, err)
	}

	if err := tapeBuild([]string{tape, "week1"}, false, false, &out); err == nil || !strings.Contains(err.Error(), "--replace") {
		t.Errorf("build over a tape: %v", err)
	}

	if err := tapeAdd([]string{tape, more}, false, &out); err != nil {
		t.Fatal(err)
	}

	out.Reset()

	if err := tapeFiles([]string{tape}, false, &out); err != nil {
		t.Fatal(err)
	}

	if got := out.String(); !strings.Contains(got, "volume WEEK1") || !strings.Contains(got, "NOTES.TXT;1") ||
		!strings.Contains(got, "MORE.DAT;1") || !strings.Contains(got, "Total of 2 files.") {
		t.Errorf("files:\n%s", got)
	}

	to := t.TempDir()
	if err := tapeExtract([]string{tape, to}, "*.DAT", &out); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(filepath.Join(to, "NOTES.TXT")); err == nil {
		t.Error("--select *.DAT extracted NOTES.TXT")
	}

	if err := tapeExtract([]string{tape, to}, "", &out); err != nil {
		t.Fatal(err)
	}

	for name, want := range map[string]string{"NOTES.TXT": "one\ntwo\n", "MORE.DAT": "three\n"} {
		if got, _ := os.ReadFile(filepath.Join(to, name)); string(got) != want {
			t.Errorf("%s extracted as %q, want %q", name, got, want)
		}
	}
}

// TestTapeFilesBlank: a tape with no volume label is refused, naming
// list as the way to see what it holds.
func TestTapeFilesBlank(t *testing.T) {
	t.Parallel()

	tape := filepath.Join(t.TempDir(), "blank.tap")
	writeTapeImage(t, tape, []string{"data", ""}, nil)

	err := tapeFiles([]string{tape}, false, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "no ANSI volume label") {
		t.Errorf("files of a blank tape: %v", err)
	}
}

// TestTapeHostFailures: a reel or a file to add that doesn't exist is
// the host's own error, and an extract whose name matches no file says
// so, none in the words of govax's packages.
func TestTapeHostFailures(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	tape := filepath.Join(dir, "kit.tap")

	var out bytes.Buffer
	if err := tapeBuild([]string{tape, "KIT001"}, false, false, &out); err != nil {
		t.Fatal(err)
	}

	missing := filepath.Join(dir, "nosuch.tap")
	for _, c := range []struct {
		name string
		err  error
		want string
	}{
		{"files", tapeFiles([]string{missing}, false, &out), "tape: open " + missing + ": "},
		{"add", tapeAdd([]string{tape, filepath.Join(dir, "nosuch.txt")}, false, &out), "tape: open " + filepath.Join(dir, "nosuch.txt") + ": "},
		{"extract", tapeExtract([]string{tape, dir}, "NOSUCH.TXT", &out), "tape: no file on " + tape + " matches NOSUCH.TXT"},
	} {
		if c.err == nil || !strings.HasPrefix(c.err.Error(), c.want) || strings.Contains(c.err.Error(), "rms:") {
			t.Errorf("%s: %v, want %q...", c.name, c.err, c.want)
		}
	}
}
