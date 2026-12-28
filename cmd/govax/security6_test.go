package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/sshline"
	"github.com/tucats/govax/internal/uaf"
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

// security6Accounts is an authorization file with SYSTEM as it comes,
// with no password, and the accounts given, each with the password
// "secret": privileged ones as SYSTEM's record has them, every
// privilege, and the others with the default record's two.
func security6Accounts(t *testing.T, privileged, plain []string) *uaf.File {
	t.Helper()

	hash, err := uaf.HashPassword("secret")
	if err != nil {
		t.Fatal(err)
	}

	f := uaf.Default()

	add := func(name string, r uaf.Record) {
		r.Username, r.Flags, r.Password, r.CLI = name, 0, hash, "DCL"
		r.UIC = uaf.NewUIC(0o200, uint32(len(f.Accounts)+1))
		f.Put(r)
	}

	for _, name := range privileged {
		add(name, uaf.SystemRecord())
	}

	for _, name := range plain {
		add(name, uaf.DefaultRecord())
	}

	return f
}

// TestSecurity6RemoteWarning: the listener's warning that no one may log
// in remotely. With vax.multiuser.unprivileged true, a file whose only
// accounts with passwords are privileged allows no remote login, and
// the warning gives the key as the reason (finding S6-2).
func TestSecurity6RemoteWarning(t *testing.T) {
	t.Parallel()

	now := time.Now()
	on := corevms.RemoteRules{Unprivileged: true, MaxSysGroup: 8}
	off := corevms.RemoteRules{MaxSysGroup: 8}

	none := security6Accounts(t, nil, nil)
	manager := security6Accounts(t, []string{"MANAGER"}, nil)
	both := security6Accounts(t, []string{"MANAGER"}, []string{"ALICE"})

	for _, c := range []struct {
		name  string
		rules corevms.RemoteRules
		file  *uaf.File
		want  string
	}{
		{"no passwords", off, none, noRemoteWarning},
		{"no passwords, the key", on, none, noRemoteWarning},
		{"a privileged account", off, manager, ""},
		{"a privileged account, the key", on, manager, noUnprivilegedWarning},
		{"both kinds", off, both, ""},
		{"both kinds, the key", on, both, ""},
	} {
		if got := remoteWarning(c.rules, c.file, now); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}

	for _, line := range strings.Split(noUnprivilegedWarning, "\n") {
		if len(line) > 80 {
			t.Errorf("%d columns: %s", len(line), line)
		}
	}
}

// TestSecurity6UnprivilegedAuthenticator: the listeners' password check
// under the key, as newChecker makes it. A privileged account is
// refused with the right password, as a disabled one is, and the
// refusal is counted in the account. An unprivileged account logs in.
func TestSecurity6UnprivilegedAuthenticator(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "sysuaf.json")
	if err := security6Accounts(t, []string{"MANAGER"}, []string{"ALICE"}).Save(path); err != nil {
		t.Fatal(err)
	}

	on := authenticator(path, corevms.RemoteRules{Unprivileged: true, MaxSysGroup: 8}.Check)
	off := authenticator(path, corevms.RemoteRules{MaxSysGroup: 8}.Check)

	for _, c := range []struct {
		name           string
		check          func(username, password string) sshline.AuthResult
		user, password string
		want           sshline.AuthResult
	}{
		{"the key", on, "MANAGER", "secret", sshline.AuthRefused},
		{"the key", on, "MANAGER", "wrong", sshline.AuthRefused},
		{"the key", on, "ALICE", "secret", sshline.AuthOK},
		{"the key", on, "ALICE", "wrong", sshline.AuthWrongPassword},
		{"no key", off, "MANAGER", "secret", sshline.AuthOK},
		{"no key", off, "ALICE", "secret", sshline.AuthOK},
	} {
		if got := c.check(c.user, c.password); got != c.want {
			t.Errorf("%s, %s/%s: %d, want %d", c.name, c.user, c.password, got, c.want)
		}
	}

	f, err := uaf.Load(path)
	if err != nil {
		t.Fatal(err)
	}

	if r, _ := f.Find("MANAGER"); r == nil || r.LoginFailures != 2 {
		t.Errorf("MANAGER's refusals weren't counted: %+v", r)
	}
}
