package rms

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestImageLocatorBuiltin checks rule 4: an image built into govax is
// found last, after the host's files, and only for its own name.
func TestImageLocatorBuiltin(t *testing.T) {
	image := []byte("FTNRTL's bytes")
	builtin := func(name string) ([]byte, bool) {
		if name == "FTNRTL" {
			return image, true
		}

		return nil, false
	}

	dir := t.TempDir()
	l := ImageLocator{Library: dir, Builtin: builtin}

	found, err := l.Find("ftnrtl")
	if err != nil || string(found.Builtin) != string(image) || found.Location.Name != "FTNRTL.EXE (built into govax)" {
		t.Errorf("built-in: %+v, %v", found, err)
	}

	var notFound *ImageNotFoundError
	if _, err := l.Find("OTHER"); !errors.As(err, &notFound) {
		t.Errorf("OTHER: %v, want ImageNotFoundError", err)
	}

	// A file in the host library directory comes first.
	path := filepath.Join(dir, "ftnrtl.exe")
	if err := os.WriteFile(path, []byte("the user's"), 0o644); err != nil {
		t.Fatal(err)
	}

	found, err = l.Find("FTNRTL")
	if err != nil || found.Builtin != nil || !found.Location.Host || !strings.EqualFold(filepath.Base(found.Location.Name), "ftnrtl.exe") {
		t.Errorf("host file: %+v, %v", found, err)
	}
}

// TestFindMessageFile checks what a message pointer's file specification
// finds (FindMessageFile): a volume file, by the default
// SYS$MESSAGE:.EXE, the highest version. A pointer's text comes from an
// image that a user supplied, so the test also gives texts that must
// find nothing: a wildcard, a host path, a name that RMS can't parse,
// and a file that is not there.
func TestFindMessageFile(t *testing.T) {
	s, vol, _ := newTwoVolumeSession(t)
	defineTestLogical(t, s.Logicals, "SYS$MESSAGE", "DUA0:[000000]")
	defineTestLogical(t, s.Logicals, "ELSEWHERE", "DUA0:[000000]OTHER.EXE")

	createTestFile(t, vol, "PTRFILE.EXE", "version one")
	createTestFile(t, vol, "PTRFILE.EXE", "version two")
	createTestFile(t, vol, "OTHER.EXE", "another file")
	createTestFile(t, vol, "PLAIN.TXT", "not an image")

	for _, tc := range []struct {
		name, want string
	}{
		// A name alone: SYS$MESSAGE, the type EXE, the highest version.
		{"PTRFILE", "PTRFILE.EXE;2"},
		{"ptrfile", "PTRFILE.EXE;2"},
		{"PTRFILE;1", "PTRFILE.EXE;1"},
		{"DUA0:[000000]PTRFILE", "PTRFILE.EXE;2"},
		{"PLAIN.TXT", "PLAIN.TXT;1"},

		// A name that is a logical name leads where the name says.
		{"ELSEWHERE", "OTHER.EXE;1"},
	} {
		loc, err := s.FindMessageFile(tc.name)
		if err != nil || loc.Host || !strings.HasSuffix(loc.Name, tc.want) {
			t.Errorf("%q: %+v, %v; want a volume file that ends %s", tc.name, loc, err, tc.want)
		}
	}

	host := filepath.Join(t.TempDir(), "host.exe")
	if err := os.WriteFile(host, []byte("a host file"), 0o644); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{
		"NOSUCH",
		"*",
		"PTR%ILE",
		"PTRFILE.*",
		"[...]PTRFILE",
		host,
		`"` + host + `"`,
		"/etc/hosts",
		"NODE::PTRFILE",
		"TT:",
		"NL:",
		"",
		"::::",
		strings.Repeat("A", 300),
	} {
		var notFound *NotFoundError

		loc, err := s.FindMessageFile(name)
		if !errors.As(err, &notFound) {
			t.Errorf("%q: %+v, %v; want a NotFoundError", name, loc, err)
		}
	}
}

// TestReadRawFileUpTo checks the read of a file that may hold so many
// bytes at most: a file within the limit is read whole, and a longer one
// is refused unread, on a volume and on the host.
func TestReadRawFileUpTo(t *testing.T) {
	s, vol, _ := newTwoVolumeSession(t)

	const content = "twelve bytes"

	createTestFile(t, vol, "SIZED.EXE", content)

	host := filepath.Join(t.TempDir(), "sized.exe")
	if err := os.WriteFile(host, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	for _, loc := range []FileLocation{{Name: "DUA0:[000000]SIZED.EXE"}, {Name: host, Host: true}} {
		for _, limit := range []int64{0, int64(len(content)), 1000} {
			data, _, err := s.ReadRawFileUpTo(loc, limit)
			if err != nil || string(data) != content {
				t.Errorf("%s, limit %d: %q, %v; want the file", loc.Name, limit, data, err)
			}
		}

		var large *TooLargeError

		data, _, err := s.ReadRawFileUpTo(loc, int64(len(content))-1)
		if !errors.As(err, &large) || data != nil {
			t.Errorf("%s, a limit one byte short: %q, %v; want a TooLargeError", loc.Name, data, err)
		} else if large.Size != int64(len(content)) || large.Limit != int64(len(content))-1 {
			t.Errorf("%s: the error is %+v", loc.Name, large)
		}
	}
}
