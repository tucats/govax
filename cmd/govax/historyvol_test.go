package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// withHistoryHost gives one test's scripted sessions a host history file
// of their own (historyHostFile), put back when it ends, and returns its
// path.
func withHistoryHost(t *testing.T) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "host", "history.txt")
	saved := historyHostFile
	historyHostFile = path

	t.Cleanup(func() { historyHostFile = saved })

	return path
}

// historySession runs govax once with script typed at the prompt, and returns
// its output.
func historySession(t *testing.T, script string) string {
	t.Helper()

	var buf bytes.Buffer

	if err := run(nil, 0, 0, &buf, readCloser{strings.NewReader(script)}, nil); err != nil {
		t.Fatalf("run: %v\n%s", err, buf.String())
	}

	return buf.String()
}

// TestHistoryOnVolume: with vax.console.history and a system volume,
// SYSTEM's console history is
// SYS$LOGIN:GOVAX$HISTORY_DCL.DAT, seeded once from the host file, owned
// by SYSTEM and readable by it alone, and added to by each session; the
// debugger's is a file of its own (Phase 118, subtask 6).
func TestHistoryOnVolume(t *testing.T) {
	withSystemVolume(t, systemFlags{file: filepath.Join(t.TempDir(), "govax-system.dsk")})
	setConfig(t, "vax.console.history", "true")
	host := withHistoryHost(t)

	if err := os.MkdirAll(filepath.Dir(host), 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(host, []byte("OLD COMMAND\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	historySession(t, "SHOW DEFAULT\nDEBUG\nSHOW REGISTERS\nEXIT\nEXIT\n")
	historySession(t, "SHOW TIME\nEXIT\n")

	out := historySession(t, "TYPE SYS$LOGIN:GOVAX$HISTORY_DCL.DAT\n"+
		"TYPE SYS$LOGIN:GOVAX$HISTORY_DEBUG.DAT\n"+
		"DIRECTORY/SECURITY SYS$LOGIN:GOVAX$HISTORY_DCL.DAT\nEXIT\n")

	// The console's file, in order: the seed, the first session's, the
	// second's (the third's TYPE was added as it was read, after the
	// file was typed).
	dcl := "OLD COMMAND\nSHOW DEFAULT\nDEBUG\nEXIT\nSHOW TIME\nEXIT\n"
	if !strings.Contains(strings.ReplaceAll(out, "\r", ""), dcl) {
		t.Errorf("the console's history isn't %q:\n%s", dcl, out)
	}

	if !strings.Contains(out, "SHOW REGISTERS") {
		t.Errorf("the debugger's history lacks SHOW REGISTERS:\n%s", out)
	}

	if !strings.Contains(out, "[SYSTEM]") || !strings.Contains(out, "(RWED,RWED,,)") {
		t.Errorf("the file isn't SYSTEM's alone:\n%s", out)
	}

	// The host file was a seed only: the sessions' commands went to the
	// volume.
	if data, _ := os.ReadFile(host); string(data) != "OLD COMMAND\n" {
		t.Errorf("the host file changed: %q", data)
	}
}

// TestHistoryWithoutVolume: with vax.console.history but no volume for
// the login directory (no system volume), the history is kept in the host
// files.
func TestHistoryWithoutVolume(t *testing.T) {
	setConfig(t, "vax.console.history", "true")
	host := withHistoryHost(t)

	historySession(t, "SHOW DEFAULT\nEXIT\n")

	if data, err := os.ReadFile(host); err != nil || string(data) != "SHOW DEFAULT\nEXIT\n" {
		t.Errorf("the host file is %q, %v; want the session's commands", data, err)
	}
}

// TestHistoryOnHostByDefault: without vax.console.history, a system volume
// makes no difference: the history is the host files', and no history
// file is made in the login directory.
func TestHistoryOnHostByDefault(t *testing.T) {
	withSystemVolume(t, systemFlags{file: filepath.Join(t.TempDir(), "govax-system.dsk")})
	host := withHistoryHost(t)

	historySession(t, "SHOW DEFAULT\nEXIT\n")

	if data, err := os.ReadFile(host); err != nil || string(data) != "SHOW DEFAULT\nEXIT\n" {
		t.Errorf("the host file is %q, %v; want the session's commands", data, err)
	}

	out := historySession(t, "DIRECTORY SYS$LOGIN:GOVAX$HISTORY*.*\nEXIT\n")
	if !strings.Contains(out, "%DIRECT-W-NOFILES") && !strings.Contains(out, "no files found") {
		t.Errorf("history files were made in the login directory:\n%s", out)
	}
}

// TestRecallAtConsole: process 1's RECALL works over the console's DCL
// history. RECALL/ALL numbers it, the newest first, leaving RECALL out;
// RECALL n makes the command the next line's starting text, so that an
// empty line runs it; RECALL/ERASE empties the history file too
// (docs/planning/PHASE-143 - terminal line editing.md, Decision 7).
func TestRecallAtConsole(t *testing.T) {
	host := withHistoryHost(t)

	out := historySession(t, "SHOW DEFAULT\nX = 1\nRECALL/ALL\nRECALL 2\n\nRECALL/ALL\nEXIT\n")

	if want := "  1 X = 1\n  2 SHOW DEFAULT\n"; !strings.Contains(out, want) {
		t.Errorf("the first RECALL/ALL isn't %q:\n%s", want, out)
	}

	if want := "  1 SHOW DEFAULT\n  2 X = 1\n  3 SHOW DEFAULT\n"; !strings.Contains(out, want) {
		t.Errorf("RECALL 2 and an empty line didn't run SHOW DEFAULT again:\n%s", out)
	}

	if data, err := os.ReadFile(host); err != nil || string(data) != "SHOW DEFAULT\nX = 1\nSHOW DEFAULT\nEXIT\n" {
		t.Errorf("the host file is %q, %v", data, err)
	}

	// A later session numbers the history the earlier left; /ERASE
	// empties it and its file.
	out = historySession(t, "RECALL/ALL\nRECALL/ERASE\nRECALL/ALL\nEXIT\n")

	if want := "  1 EXIT\n  2 SHOW DEFAULT\n"; !strings.Contains(out, want) {
		t.Errorf("the second session's RECALL/ALL isn't %q:\n%s", want, out)
	}

	if strings.Count(out, "  1 ") != 1 {
		t.Errorf("RECALL/ALL after RECALL/ERASE listed commands:\n%s", out)
	}

	if data, err := os.ReadFile(host); err != nil || strings.TrimSpace(string(data)) != "EXIT" {
		t.Errorf("after RECALL/ERASE the host file is %q, %v; want the EXIT after it", data, err)
	}
}

// TestHostHistoryFor: at a console anyone may log in at, the profile's
// host history files are SYSTEM's and the account govax was started
// for, and no one else's (docs/planning/PHASE-185 - console logins.md,
// D.13), whose recall, without vax.console.history, has no store and is
// kept in memory.
func TestHostHistoryFor(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		account, host string
		want          bool
	}{
		{"SYSTEM", "", true},
		{"system", "ALICE", true},
		{"ALICE", "alice", true},
		{"ALICE", "", false},
		{"BOB", "ALICE", false},
	} {
		if got := hostHistoryFor(c.account, c.host); got != c.want {
			t.Errorf("hostHistoryFor(%q, %q) = %v, want %v", c.account, c.host, got, c.want)
		}
	}

	if s := historyStoreFor(nil, "BOB", "", false); s != nil {
		t.Errorf("BOB's store without host files or the volume: %T, want none", s)
	}
}
