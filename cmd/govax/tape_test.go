package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/tapeimage"
)

// writeTapeImage writes a tape image at path: the records (a string each)
// and tape marks ("" stands for a tape mark) in order, then the bytes of
// tail as they are (a stale tail, an end-of-medium marker).
func writeTapeImage(t *testing.T, path string, objects []string, tail []byte) {
	t.Helper()

	buf := tapeimage.NewBuffer(nil)

	tp, _, err := tapeimage.Open(buf, tapeimage.Options{})
	if err != nil {
		t.Fatal(err)
	}

	for _, o := range objects {
		if o == "" {
			_, err = tp.WriteTapeMark()
		} else {
			_, err = tp.WriteRecord([]byte(o), false)
		}

		if err != nil {
			t.Fatal(err)
		}
	}

	if err := os.WriteFile(path, append(buf.Bytes(), tail...), 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestTapeList: a listing collapses runs of records of one size, ends with
// where the data ends and the stale bytes after it, and sums the records.
func TestTapeList(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "REEL.TAP")
	writeTapeImage(t, path, []string{strings.Repeat("V", 80), "1234", "5678", "abcd", "", "xyz", "", ""},
		[]byte{0xFF, 0xFF, 0xFF, 0xFF, 1, 2})

	var out bytes.Buffer
	if err := tapeList([]string{path}, false, &out); err != nil {
		t.Fatal(err)
	}

	want := path + ": 154 bytes\n" +
		"      Offset  Object\n" +
		"           0  record of 80 bytes\n" +
		"          88  3 records of 4 bytes\n" +
		"         124  tape mark\n" +
		"         128  record of 3 bytes\n" +
		"         140  tape mark\n" +
		"         144  tape mark\n" +
		"         148  end of data: an end-of-medium marker\n" +
		"              6 bytes after it, never read\n" +
		"\n" +
		"  5 records (95 bytes of data), 3 tape marks\n" +
		"  Record sizes: 3 (1), 4 (3), 80 (1)\n"

	if out.String() != want {
		t.Errorf("list:\n%s\nwant:\n%s", out.String(), want)
	}

	// --all lists the run's records one by one.
	out.Reset()

	if err := tapeList([]string{path}, true, &out); err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(out.String(), "         100  record of 4 bytes\n") {
		t.Errorf("list --all:\n%s", out.String())
	}

	if err := tapeList(nil, false, &out); err == nil {
		t.Error("list with no file succeeded")
	}
}

// TestTapeCheck: a tape whose data ends at the end of its file, or at an
// end-of-medium marker, is well-formed; one with an invalid object isn't,
// and check's error says so (govax's exit status 1).
func TestTapeCheck(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	good := filepath.Join(dir, "good.tap")
	marked := filepath.Join(dir, "marked.tap")
	bad := filepath.Join(dir, "bad.tap")

	writeTapeImage(t, good, []string{"HDR1", "", ""}, nil)
	writeTapeImage(t, marked, []string{"HDR1"}, []byte{0xFF, 0xFF, 0xFF, 0xFF, 9})
	writeTapeImage(t, bad, []string{"HDR1"}, []byte{4, 0, 0, 0, 'x', 'y', 'z', 'w', 5, 0, 0, 0})

	var out bytes.Buffer
	if err := tapeCheck([]string{good, marked}, &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}

	want := good + ": well-formed: 1 record, 2 tape marks\n" +
		marked + ": well-formed: 1 record, 0 tape marks\n" +
		"  the data ends at an end-of-medium marker at offset 12; 5 bytes from there on are never read\n"
	if out.String() != want {
		t.Errorf("check:\n%s\nwant:\n%s", out.String(), want)
	}

	out.Reset()

	if err := tapeCheck([]string{bad}, &out); !errors.Is(err, errTapeProblems) {
		t.Fatalf("check of a bad tape: %v", err)
	}

	if want := bad + ": not well-formed: an invalid object at offset 12; the 12 bytes from there on are never read\n"; out.String() != want {
		t.Errorf("check:\n%s\nwant:\n%s", out.String(), want)
	}
}

// TestTapeCreate: create makes an empty file, its owner's alone, and
// refuses one that exists unless asked to replace it.
func TestTapeCreate(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "blank.tap")

	var out bytes.Buffer
	if err := tapeCreate([]string{path}, false, &out); err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(path)
	if err != nil || info.Size() != 0 || info.Mode().Perm() != 0o600 {
		t.Fatalf("created: %v %v", info, err)
	}

	writeTapeImage(t, path, []string{"data"}, nil)

	if err := tapeCreate([]string{path}, false, &out); err == nil || !strings.Contains(err.Error(), "--replace") {
		t.Fatalf("create over a tape: %v", err)
	}

	if err := tapeCreate([]string{path}, true, &out); err != nil {
		t.Fatal(err)
	}

	if info, _ := os.Stat(path); info.Size() != 0 {
		t.Fatalf("replaced tape is %d bytes", info.Size())
	}
}

// TestTapeTrim: trim drops the bytes after the end of the data, which then
// reads the same; a tape with nothing after its data is left alone.
func TestTapeTrim(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "stale.tap")
	writeTapeImage(t, path, []string{"VOL1", "", ""}, []byte{0xFF, 0xFF, 0xFF, 0xFF, 7, 7, 7})

	var out bytes.Buffer
	if err := tapeTrim([]string{path}, &out); err != nil {
		t.Fatal(err)
	}

	if want := path + ": 7 bytes trimmed after an end-of-medium marker at offset 20; now 20 bytes\n"; out.String() != want {
		t.Errorf("trim:\n%s\nwant:\n%s", out.String(), want)
	}

	tf, err := readTape(path)
	if err != nil || tf.size != 20 || tf.sum.Records != 1 || tf.sum.TapeMarks != 2 || tf.stale() != 0 {
		t.Fatalf("after trim: %+v %v", tf.sum, err)
	}

	out.Reset()

	if err := tapeTrim([]string{path}, &out); err != nil || out.String() != path+": nothing to trim\n" {
		t.Fatalf("trim again: %q %v", out.String(), err)
	}
}
