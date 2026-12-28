package sshline_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/sshline"
	"github.com/tucats/govax/internal/testproc"
)

// TestSecurity6WindowSize is docs/SECURITY.md's finding S6-3: an SSH
// client states its window's size in 32 bits, and govax took the width
// as it came for the terminal's device buffer size, by which RMS sizes
// its buffer for a read of the terminal and the commands lay out what
// they write. A client asks here for a window of four billion columns
// by seventy thousand rows, at its login and again by a window change.
// The terminal is held to VMS's largest, 511 columns by 255 rows, as a
// browser's is. (Before, $GETDVI gave the width as -294967296, SHOW
// TERMINAL as 10240, its low 16 bits, and the page as 112, 70,000's low
// byte; nothing failed.)
func TestSecurity6WindowSize(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	ss := newSSHSystem(t, multitest.Options{}, sshline.Config{})

	c := ss.login("alice")

	const columns, rows = 4_000_000_000, 70_000

	if err := c.sess.WindowChange(rows, columns); err != nil {
		t.Fatal(err)
	}

	ss.run(c, func() bool { return ss.unitWidth("TTA0") != 80 })

	size := func() string {
		return ss.sys.Dispatch(`WRITE SYS$OUTPUT F$GETDVI("TTA0:","DEVBUFSIZ"), " ", F$GETDVI("TTA0:","TT_PAGE")`)
	}

	if got := size(); got != "511 255\n" {
		t.Errorf("the unit's size after the window change: %q, want 511 by 255", got)
	}

	// What goes by the width: SHOW TERMINAL, and HELP's list of topics,
	// which HELP lays out in as many columns as the width has room for.
	prompts := 1

	for _, keys := range []string{"SHOW TERMINAL\r", "HELP\r\r"} {
		prompts++

		c.send(t, keys)
		ss.run(c, c.has("\n$ ", prompts))
	}

	text := c.text()

	if !strings.Contains(text, "Width: 511") || !strings.Contains(text, "Page:  255") {
		t.Errorf("SHOW TERMINAL doesn't show 511 by 255:\n%s", text)
	}

	// The topics take more than one line of 511 columns: at four billion
	// columns they were one line.
	_, topics, _ := strings.Cut(text, "Additional information available:")
	topics, _, _ = strings.Cut(topics, "Topic?")

	longest := 0
	for _, line := range strings.Split(topics, "\n") {
		longest = max(longest, len(line))
	}

	if longest == 0 || longest > 511 || strings.Count(strings.TrimSpace(topics), "\n") == 0 {
		t.Errorf("HELP's topics, the longest line %d characters:\n%s", longest, topics)
	}
}

// TestSecurity6WindowSizeAtLogin is the same size asked for with the
// terminal, before the login.
func TestSecurity6WindowSizeAtLogin(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	ss := newSSHSystem(t, multitest.Options{}, sshline.Config{})
	ss.columns, ss.rows = 4_000_000_000, 70_000

	c := ss.login("alice")

	if got := ss.sys.Dispatch(`WRITE SYS$OUTPUT F$GETDVI("TTA0:","DEVBUFSIZ"), " ", F$GETDVI("TTA0:","TT_PAGE")`); got != "511 255\n" {
		t.Errorf("the unit's size: %q, want 511 by 255", got)
	}

	c.send(t, "SHOW TERMINAL\r")
	ss.run(c, c.has("\n$ ", 2))

	if text := c.text(); !strings.Contains(text, "Width: 511") {
		t.Errorf("SHOW TERMINAL:\n%s", text)
	}
}
