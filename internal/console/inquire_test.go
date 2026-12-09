package console

import (
	"testing"

	"github.com/tucats/govax/internal/corevms"
)

// TestConsoleInquiry: single-user govax's console takes its window's size
// at process 1's login, as a multiuser session's terminal does, in place
// of STARTUP.COM's 80 by 24; SET TERMINAL/INQUIRE asks the window again,
// /INQUIRE=OLD takes 80 by 24, a qualifier given with /INQUIRE changes its
// answer, and a terminal whose line reports no size is left as it was.
func TestConsoleInquiry(t *testing.T) {
	t.Parallel()
	c := bootedConsole(t)
	d := NewDispatcher(c, loadEvaxGrammar(t))

	// The host window: 150 columns by 40 lines.
	host := corevms.NewVirtualLine("vt100", 150, 40)
	c.HostLine = host

	size := func(when string, columns, rows int) {
		t.Helper()

		s, st := c.RTL.TerminalSettings("TT")
		if st != 0 {
			t.Fatalf("%s: TerminalSettings status %#x", when, st)
		}

		if int(s.Width) != columns || int(s.Page) != rows {
			t.Errorf("%s: %d by %d, want %d by %d", when, s.Width, s.Page, columns, rows)
		}
	}

	size("after STARTUP.COM", 80, 24)

	if _, err := c.LogIn("SYSTEM", ""); err != nil {
		t.Fatal(err)
	}

	size("after the login", 150, 40)

	mustDispatch(t, d, "SET TERMINAL/WIDTH=100/PAGE=30/DEVICE_TYPE=LA36")
	size("after SET TERMINAL/WIDTH=100", 100, 30)

	mustDispatch(t, d, "SET TERMINAL/INQUIRE")
	size("after /INQUIRE", 150, 40)

	if s, _ := c.RTL.TerminalSettings("TT"); s.Type != 96 {
		t.Errorf("type %d after /INQUIRE, want a VT100's 96", s.Type)
	}

	mustDispatch(t, d, "SET TERMINAL/INQUIRE=OLD")
	size("after /INQUIRE=OLD", 80, 24)

	host.Resize(132, 50)
	mustDispatch(t, d, "SET TERMINAL/INQUIRE/PAGE=60")
	size("after /INQUIRE/PAGE=60", 132, 60)

	// No answer: the line reports no size.
	c.HostLine = corevms.NewVirtualLine("", 0, 0)
	mustDispatch(t, d, "SET TERMINAL/INQUIRE")
	size("after an unanswered /INQUIRE", 132, 60)
}
