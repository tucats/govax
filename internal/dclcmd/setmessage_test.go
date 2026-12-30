package dclcmd

import (
	"os"
	"path/filepath"
	"testing"
)

// TestMessageFileEntries checks which files SET MESSAGE takes for a
// message file, by the files that VMS 7.1's SET MESSAGE accepted and
// refused (testdata/msg214b's M01, M02, M04, and M06). The files are
// VMS's own, as its MESSAGE and LINK made them.
func TestMessageFileEntries(t *testing.T) {
	t.Parallel()

	dir := filepath.Join("..", "..", "testdata", "msg214b", "vax")

	for _, tc := range []struct {
		file     string
		accepted bool
		messages int
	}{
		// LINK/SHAREABLE of a message module alone.
		{"bafile.exe", true, 7},
		{"bbfile.exe", true, 3},
		{"bofile.exe", true, 1},

		// A program with no messages, one with a message section among
		// its sections, one whose message section points to a file, a
		// shareable image whose messages follow its code, and an object
		// module.
		{"mb0.exe", false, 0},
		{"mb1.exe", false, 0},
		{"mbp.exe", false, 0},
		{"mbshr.exe", false, 0},
		{"ba.obj", false, 0},
	} {
		data, err := os.ReadFile(filepath.Join(dir, tc.file))
		if err != nil {
			t.Fatal(err)
		}

		entries, ok := messageFileEntries(data)
		if ok != tc.accepted {
			t.Errorf("%s: accepted %v, want %v", tc.file, ok, tc.accepted)

			continue
		}

		count := 0

		for _, e := range entries {
			if e.Messages != nil {
				count += len(e.Messages.Messages)
			}
		}

		if count != tc.messages {
			t.Errorf("%s: %d messages, want %d", tc.file, count, tc.messages)
		}
	}

	// What is no image at all, and a message file cut short.
	whole, err := os.ReadFile(filepath.Join(dir, "bafile.exe"))
	if err != nil {
		t.Fatal(err)
	}

	for name, data := range map[string][]byte{
		"an empty file":       nil,
		"text":                []byte("$ WRITE SYS$OUTPUT \"a command procedure\"\n"),
		"zeros":               make([]byte, 2048),
		"the header alone":    whole[:512],
		"half of the section": whole[:768],
	} {
		if _, ok := messageFileEntries(data); ok {
			t.Errorf("%s was taken for a message file", name)
		}
	}
}

// FuzzMessageFileEntries checks that no file's bytes make the check
// panic.
func FuzzMessageFileEntries(f *testing.F) {
	for _, name := range []string{"bafile.exe", "mbshr.exe", "mbp.exe"} {
		if data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "msg214b", "vax", name)); err == nil {
			f.Add(data)
		}
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		entries, ok := messageFileEntries(data)
		if ok && len(entries) == 0 {
			t.Fatal("a message file with no entries")
		}
	})
}
