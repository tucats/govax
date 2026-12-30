//go:build darwin || linux

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestOneShotEndsRow: a one-shot command at a terminal leaves the cursor
// at the start of an empty row when govax ends, so that the host shell's
// prompt doesn't write over the command's last line. A program's record
// goes to the terminal as VMS's driver sends it, text and a carriage
// return with the line feed owed to the next output (corevms's lfOwed):
// govax's end sends the owed line feed (Terminal.EndRow,
// drivenConsole.close), and the output ends with CR LF. A command whose
// output ended its own row (TYPE's) gets no blank row after it.
func TestOneShotEndsRow(t *testing.T) {
	t.Parallel()

	t.Run("record", func(t *testing.T) {
		t.Parallel()

		image, err := filepath.Abs(filepath.Join("..", "..", "testdata", "mar", "vax", "hello.exe"))
		if err != nil {
			t.Fatal(err)
		}

		g := startPTY(t, "run", image)

		if status := g.exitStatus(); status != 0 {
			t.Fatalf("exit status %d, want 0:\n%s", status, g.text())
		}

		if raw := g.raw(); !strings.HasSuffix(raw, "Hello, world!\r\n") {
			t.Errorf("the output ends %q, want the program's line ended by CR LF", tail(raw, 24))
		}
	})

	t.Run("ended row", func(t *testing.T) {
		t.Parallel()

		home := t.TempDir()
		if err := os.WriteFile(filepath.Join(home, "notes.txt"), []byte("one\ntwo\n"), 0o600); err != nil {
			t.Fatal(err)
		}

		g := startPTYCommand(t, asGovaxAt(t, home, home, "TYPE", "notes.txt"))

		if status := g.exitStatus(); status != 0 {
			t.Fatalf("exit status %d, want 0:\n%s", status, g.text())
		}

		if text := g.text(); !strings.HasSuffix(text, "one\ntwo\n") || strings.HasSuffix(text, "two\n\n") {
			t.Errorf("the output ends %q, want the file's lines and no blank row after them", tail(text, 24))
		}
	})
}

// tail is the last n bytes of s, or all of it.
func tail(s string, n int) string {
	if len(s) <= n {
		return s
	}

	return s[len(s)-n:]
}
