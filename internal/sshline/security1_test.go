package sshline

import (
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// TestUsernameControlCharacters: an SSH client's username, which may
// hold any bytes and is reported before any login, reaches the events
// with no control character in it (finding S1-6 of docs/SECURITY.md's
// first audit: a newline forged a line in a headless system's log, and
// an escape sequence reached the operator's terminal).
func TestUsernameControlCharacters(t *testing.T) {
	var mu sync.Mutex

	var events []string

	ts := startServer(t, Config{Event: func(s string) {
		mu.Lock()
		events = append(events, s)
		mu.Unlock()
	}}, "")

	user := "bob from 10.9.9.9\n29-DEC-2026 00:00:00 authentication failed\x1b]0;x\x07\x1b[2J"
	cfg := &ssh.ClientConfig{User: user, Auth: []ssh.AuthMethod{ssh.Password("x")},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), Timeout: 5 * time.Second} //nolint:gosec // a test's own server

	if _, err := ssh.Dial("tcp", ts.addr(), cfg); err == nil {
		t.Fatal("the login succeeded")
	}

	mu.Lock()
	defer mu.Unlock()

	if len(events) == 0 {
		t.Fatal("no event")
	}

	for _, e := range events {
		if strings.ContainsAny(e, "\n\r\x1b\x07") {
			t.Errorf("an event holds a control character: %q", e)
		}
	}
}
