//go:build darwin || linux

package sshline_test

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/govax/internal/sshline"
	"github.com/tucats/govax/internal/testproc"
)

// EDIT on a remote terminal (docs/planning/PHASE-147 - SSH.md, Decision
// 10): the editor runs on a pseudo-terminal the SSH session relays, for an
// account the host's gate lets through, while the machine runs the other
// sessions.

// carol is an account with SYSPRV, which a multiuser system's host gate
// asks of a host program.
var carol = corevms.UserAccount{Name: "CAROL", UIC: 0o200<<16 | 0o3, Privileges: security.PrivSYSPRV}

// testEditor is an editor for the tests: it leaves its process ID in
// editor.pid, beside the scratch directories; says it has a terminal, its
// type, and its size; then reads one line and writes it as the file.
const testEditor = `#!/bin/sh
echo $$ > "$(dirname "$(dirname "$1")")/editor.pid"
test -t 0 || { echo "no terminal"; exit 3; }
echo "EDITOR TERM=$TERM SIZE=$(stty size)"
read line
printf '%s\n' "$line" > "$1"
`

// editSystem is an SSH system whose editor is testEditor, and the
// directory of its scratch directories, the host open to its SSH users.
func editSystem(t *testing.T) (*sshSystem, string) {
	t.Helper()

	return editSystemWith(t, true)
}

// editSystemWith is editSystem, the host open to the SSH users or not
// (vax.multiuser.host).
func editSystemWith(t *testing.T, hostOpen bool) (*sshSystem, string) {
	t.Helper()

	dir := t.TempDir()
	editor := filepath.Join(dir, "editor.sh")

	if err := os.WriteFile(editor, []byte(testEditor), 0o700); err != nil { //nolint:gosec // a script the test runs
		t.Fatal(err)
	}

	ss := newSSHSystem(t, multitest.Options{
		Homes:    true,
		Budget:   20 * time.Second,
		Accounts: []corevms.UserAccount{carol},
		Settings: map[string]string{
			"vax.editor.command": editor,
			"vax.editor.scratch": dir,
			// EDIT/HOST's editor is a host program: open the host to an
			// SSH user (docs/planning/PHASE-186 - host lockdown.md).
			corevms.MultiuserHostSetting: strconv.FormatBool(hostOpen),
		},
	}, sshline.Config{})

	ss.sys.C.OffloadAlways = true

	return ss, dir
}

func TestSSHEdit(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	ss, _ := editSystem(t)

	c := ss.login("carol")
	b := ss.login("bob")

	// SYSPRV is CAROL's authorized privilege, not a default one.
	c.send(t, "SET PROCESS/PRIVILEGES=SYSPRV\r")
	ss.run(c, c.has("$ ", 2))

	c.send(t, "EDIT/HOST NOTE.TXT\r")
	ss.run(c, c.has("EDITOR TERM=vt100 SIZE=24 80", 1))

	// The editor waits for its line: the machine runs BOB's command.
	b.send(t, "WRITE SYS$OUTPUT \"bob runs\"\r")
	ss.run(b, b.has("bob runs", 2))

	c.send(t, "typed by carol\r")
	ss.run(c, c.has("%EDIT-S-CREATED", 1))

	if !strings.Contains(c.text(), "NOTE.TXT;1 created, 1 line") {
		t.Errorf("CAROL's session:\n%s", c.text())
	}

	// The keys are DCL's again.
	c.send(t, "TYPE NOTE.TXT\r")
	ss.run(c, c.has("$ ", 4))

	if !strings.Contains(c.text(), "$ TYPE NOTE.TXT\ntyped by carol\n$ ") {
		t.Errorf("CAROL's TYPE:\n%s", c.text())
	}
}

func TestSSHEditRefused(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	ss, _ := editSystem(t)

	// BOB has no SYSPRV: the host's gate.
	b := ss.login("bob")
	b.send(t, "EDIT/HOST NOTE.TXT\r")
	ss.run(b, b.has("$ ", 2))

	if !strings.Contains(b.text(), "%SYSTEM-F-NOPRIV") || strings.Contains(b.text(), "EDITOR") {
		t.Errorf("BOB's EDIT:\n%s", b.text())
	}
}

// TestSSHEditLocked: with the host closed to remote users, the default,
// EDIT/HOST is refused to CAROL even with SYSPRV, and no editor runs
// (docs/planning/PHASE-186 - host lockdown.md, D.3).
func TestSSHEditLocked(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	ss, _ := editSystemWith(t, false)

	c := ss.login("carol")
	c.send(t, "SET PROCESS/PRIVILEGES=SYSPRV\r")
	ss.run(c, c.has("$ ", 2))

	c.send(t, "EDIT/HOST NOTE.TXT\r")
	ss.run(c, c.has("$ ", 3))

	if !strings.Contains(c.text(), "%SYSTEM-F-NOPRIV") || strings.Contains(c.text(), "EDITOR") {
		t.Errorf("CAROL's EDIT:\n%s", c.text())
	}
}

func TestSSHEditNoPTY(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	ss, _ := editSystem(t)

	ch := ss.dialing("carol", password, true)

	var (
		d   dialed
		got bool
	)

	ss.run(nil, func() bool {
		if !got {
			select {
			case d = <-ch:
				got = true
			default:
				return false
			}
		}

		return d.err != nil || d.c.has("$ ", 1)()
	})

	if d.err != nil {
		t.Fatal(d.err)
	}

	c := d.c

	// A script's session has no terminal for the editor.
	c.send(t, "SET PROCESS/PRIVILEGES=SYSPRV\nEDIT/HOST NOTE.TXT\n")
	ss.run(c, c.has("$ ", 3))

	if !strings.Contains(c.text(), "%GOVAX-E-NOTREMOTE, EDIT is not available on a remote terminal") {
		t.Errorf("EDIT with no pty:\n%s", c.text())
	}
}

func TestSSHEditHangUp(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	ss, dir := editSystem(t)

	c := ss.login("carol")

	c.send(t, "SET PROCESS/PRIVILEGES=SYSPRV\r")
	ss.run(c, c.has("$ ", 2))

	c.send(t, "EDIT/HOST NOTE.TXT\r")
	ss.run(c, c.has("EDITOR TERM=", 1))

	// The connection goes while the editor waits: the session is
	// deleted, and the editor hung up on.
	start := time.Now()

	c.conn.Close()
	ss.run(c, func() bool { return ss.sessions() == 0 })

	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("the session went %v after its connection", took)
	}

	// The editor has ended.
	text, err := os.ReadFile(filepath.Join(dir, "editor.pid"))
	if err != nil {
		t.Fatal(err)
	}

	pid, err := strconv.Atoi(strings.TrimSpace(string(text)))
	if err != nil {
		t.Fatal(err)
	}

	for deadline := time.Now().Add(5 * time.Second); syscall.Kill(pid, 0) == nil; {
		if time.Now().After(deadline) {
			t.Fatalf("the editor, process %d, is still running", pid)
		}

		time.Sleep(20 * time.Millisecond)
	}

	// Nothing was saved.
	if out := ss.sys.Dispatch(`WRITE SYS$OUTPUT F$SEARCH("DUA1:[CAROL]NOTE.TXT")`); strings.TrimSpace(out) != "" {
		t.Errorf("a file was saved: %q", out)
	}
}
