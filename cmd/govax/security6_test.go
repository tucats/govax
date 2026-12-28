package main

import (
	"os"
	"slices"
	"strings"
	"testing"
)

// docs/SECURITY.md's sixth survey: the probes of its findings that are
// cmd/govax's to hold.

// TestSecurity6HistoryPasswords is finding S6-9: the console's command
// history is kept in a file between sessions, and nothing filtered its
// lines, so a password given on a command line (AUTHORIZE's /PASSWORD=)
// or typed as an INQUIRE's reply, both of which DCL's recall buffer
// holds as VMS's does, was kept in the clear on the host. The session's
// own RECALL still shows both; the file holds neither, nor a command
// typed at AUTHORIZE's own prompt.
func TestSecurity6HistoryPasswords(t *testing.T) {
	host := withHistoryHost(t)

	out := historySession(t, strings.Join([]string{
		"SHOW DEFAULT",
		"AUTHORIZE ADD S6USER/PASSWORD=SECRETWORD1/UIC=[200,7]",
		"AUTHORIZE MODIFY S6USER /pass = SECRETWORD2",
		`INQUIRE REPLY "Password"`,
		"SECRETWORD3",
		"AUTHORIZE",
		"MODIFY S6USER/PASSWORD=SECRETWORD4",
		"EXIT",
		"RECALL/ALL",
		"EXIT",
		"",
	}, "\n"))

	// The session's recall buffer is VMS's: the commands and the reply.
	for _, want := range []string{"AUTHORIZE ADD S6USER/PASSWORD=SECRETWORD1/UIC=[200,7]\n", " SECRETWORD3\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("RECALL/ALL doesn't list %q:\n%s", want, out)
		}
	}

	data, err := os.ReadFile(host)
	if err != nil {
		t.Fatal(err)
	}

	if strings.Contains(string(data), "SECRETWORD") {
		t.Errorf("the history file holds a password:\n%s", data)
	}

	if want := "SHOW DEFAULT\nINQUIRE REPLY \"Password\"\nAUTHORIZE\nEXIT\n"; string(data) != want {
		t.Errorf("the history file is\n%s\nwant\n%s", data, want)
	}

	// The next session recalls what the file kept.
	out = historySession(t, "RECALL/ALL\nEXIT\n")
	if strings.Contains(out, "SECRETWORD") {
		t.Errorf("the next session recalls a password:\n%s", out)
	}
}

// TestSecurity6HistoryFileCleaned: a history file that an earlier govax
// wrote, with a password in it, is rewritten without that line when it
// is first read.
func TestSecurity6HistoryFileCleaned(t *testing.T) {
	t.Parallel()

	console := t.TempDir() + "/history.txt"

	const before = "SHOW TIME\nAUTHORIZE MODIFY SYSTEM/PASSWORD=OLDSECRET\nDIRECTORY\n"
	if err := os.WriteFile(console, []byte(before), 0o600); err != nil {
		t.Fatal(err)
	}

	h := newModeHistories(hostHistory{console: console})

	if got := (historyRecall{h}).Lines(); !slices.Equal(got, []string{"SHOW TIME", "DIRECTORY"}) {
		t.Errorf("the recall buffer from the file: %q", got)
	}

	if data, _ := os.ReadFile(console); string(data) != "SHOW TIME\nDIRECTORY\n" {
		t.Errorf("the file after its first use: %q", data)
	}
}

// TestHoldsPassword: the lines the history files leave out are those
// with a /PASSWORD qualifier and a value, however PASSWORD is shortened.
func TestHoldsPassword(t *testing.T) {
	for line, want := range map[string]bool{
		"AUTHORIZE ADD X/PASSWORD=SECRET":              true,
		"authorize modify x /pass = secret":            true,
		"AUTHORIZE MODIFY X/PA=SECRET":                 true,
		"AUTHORIZE MODIFY X/PASSWORD:SECRET":           true,
		"AUTHORIZE MODIFY X/PASSWORD=(ONE,TWO)":        true,
		"MCR AUTHORIZE MODIFY X/FLAGS=DISUSER/PASSW=A": true,
		"AUTHORIZE MODIFY X/NOPASSWORD":                false,
		"AUTHORIZE MODIFY X/PWDLIFETIME=30-":           false,
		"AUTHORIZE MODIFY X/GENERATE_PASSWORD":         false,
		"SET PASSWORD":                                 false,
		"SET TERMINAL/PAGE=24":                         false,
		"SET TERMINAL/PARITY=EVEN":                     false,
		"SUBMIT/PARAMETERS=(A,B) JOB":                  false,
		"TYPE/PAGE=SAVE FILE.TXT":                      false,
		"SHOW SYMBOL PASSWORD":                         false,
		"DIRECTORY [.PASSWORD]":                        false,
	} {
		if got := holdsPassword(line); got != want {
			t.Errorf("holdsPassword(%q) = %v, want %v", line, got, want)
		}
	}
}
