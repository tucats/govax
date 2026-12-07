package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestHistoryRecall is the histories as a driven console recalls them
// (docs/planning/PHASE-152 - one footing.md, D.3): DCL's recall buffer
// starts with the console file's lines and adds to it; the debugger's
// and the assembler's prompts keep their own files; RECALL/ERASE empties
// the console's buffer and file and leaves the others.
func TestHistoryRecall(t *testing.T) {
	t.Parallel()

	console := filepath.Join(t.TempDir(), "history.txt")
	if err := os.WriteFile(console, []byte("DIRECTORY\nSHOW TIME\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	h := newModeHistories(hostHistory{console: console})
	dcl, prompts := historyRecall{h}, promptHistories{h}

	if got := dcl.Lines(); !slices.Equal(got, []string{"DIRECTORY", "SHOW TIME"}) {
		t.Errorf("DCL's recall at the start %q", got)
	}

	dcl.Add("RUN/DEBUG PROG")
	prompts.Add("debug", "GO")
	prompts.Add("asm", ".END")

	if got := prompts.Lines("debug"); !slices.Equal(got, []string{"GO"}) {
		t.Errorf("DBG>'s recall %q", got)
	}

	// A new run reads what the last one kept.
	again := newModeHistories(hostHistory{console: console})

	if got := (historyRecall{again}).Lines(); !slices.Equal(got, []string{"DIRECTORY", "SHOW TIME", "RUN/DEBUG PROG"}) {
		t.Errorf("DCL's recall in the next run %q", got)
	}

	if got := (promptHistories{again}).Lines("asm"); !slices.Equal(got, []string{".END"}) {
		t.Errorf("ASM>'s recall in the next run %q", got)
	}

	dcl.Erase()

	if got := dcl.Lines(); len(got) != 0 {
		t.Errorf("DCL's recall after RECALL/ERASE %q", got)
	}

	if data, _ := os.ReadFile(console); strings.TrimSpace(string(data)) != "" {
		t.Errorf("the console's file after RECALL/ERASE %q", data)
	}

	if got := prompts.Lines("debug"); !slices.Equal(got, []string{"GO"}) {
		t.Errorf("DBG>'s recall after RECALL/ERASE %q", got)
	}
}

// TestLazyHistory is the multiuser operator's store, chosen at its first
// use (once the session's SYS$LOGIN is defined), and only once; one that
// makes no store keeps nothing.
func TestLazyHistory(t *testing.T) {
	t.Parallel()

	console := filepath.Join(t.TempDir(), "history.txt")
	made := 0

	l := &lazyHistory{make: func() historyStore {
		made++

		return hostHistory{console: console}
	}}

	h := newModeHistories(l)
	if made != 0 {
		t.Fatalf("the store was made %d times before its first use", made)
	}

	historyRecall{h}.Add("SHOW USERS")
	historyRecall{h}.Add("SHOW SYSTEM")

	if made != 1 {
		t.Errorf("the store was made %d times, want 1", made)
	}

	if data, _ := os.ReadFile(console); string(data) != "SHOW USERS\nSHOW SYSTEM\n" {
		t.Errorf("the console's file %q", data)
	}

	none := newModeHistories(&lazyHistory{make: func() historyStore { return nil }})
	historyRecall{none}.Add("SHOW TIME")

	if got := (historyRecall{none}).Lines(); !slices.Equal(got, []string{"SHOW TIME"}) {
		t.Errorf("with no store, the recall in memory %q", got)
	}
}
