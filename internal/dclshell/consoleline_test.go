package dclshell

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
)

// TestConsoleLine: the console Terminal's line (PHASE-141, subtask 7)
// reads In and writes as the console writes, whatever they are when it
// does; its size, type, hang-up, and wake-up are the host terminal's line,
// when there is one, and nothing otherwise.
func TestConsoleLine(t *testing.T) {
	c, out := newTestInterpreter(t)
	l := consoleLine{c}

	if cols, rows := l.Size(); cols != 0 || rows != 0 || l.Type() != "" {
		t.Errorf("no host line: size %dx%d, type %q; want none", cols, rows, l.Type())
	}

	l.HangUp()             // no host line: nothing happens
	l.SetWakeUp(func() {}) // likewise

	host := corevms.NewVirtualLine("vt100", 80, 24)
	c.HostLine = host
	c.In = strings.NewReader("k")

	buf := make([]byte, 1)
	if n, err := l.Read(buf); n != 1 || err != nil || buf[0] != 'k' {
		t.Errorf("read %q, %v; want k, from In", buf[:n], err)
	}

	out.Reset()
	_, _ = l.Write([]byte("text"))

	if out.String() != "text" || host.Output() != "" {
		t.Errorf("console output %q, host line's %q; want the console's", out.String(), host.Output())
	}

	if cols, rows := l.Size(); cols != 80 || rows != 24 || l.Type() != "vt100" {
		t.Errorf("size %dx%d, type %q; want the host line's", cols, rows, l.Type())
	}

	woken := false
	l.SetWakeUp(func() { woken = true })
	host.Feed("x")

	l.HangUp()

	if !woken || !host.HungUp() {
		t.Errorf("woken %v, hung up %v; want the host line's wake-up and hang-up", woken, host.HungUp())
	}
}
