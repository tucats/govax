package console

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/uaf"
)

// TestSetPasswordProcessOne is SET PASSWORD typed at process 1's console
// (docs/planning/PHASE-151 - multiuser close-out.md, subtask 4): SYSTEM,
// with no password yet, gives itself one, as the administrator's first
// step does, and then a second SET PASSWORD with the wrong old password
// is refused, after all three passwords are asked for. The multiuser
// cases are internal/multitest's TestSetPassword.
func TestSetPasswordProcessOne(t *testing.T) {
	t.Parallel()
	c, d, buf := addUserConsole(t)

	c.In = strings.NewReader(strings.Join([]string{
		"",           // no old password
		"First Pw 1", // the new one, blanks dropped
		"firstpw1",   // again
		"wrongpw1",   // the second SET PASSWORD's old password
		"anypass1",   // its new one
		"anypass1",   // again
	}, "\n") + "\n")

	// The host terminal's echo, as cmd/govax's: off for each password,
	// its Return still echoed by the host's driver, so SET PASSWORD
	// writes no line end of its own.
	offs := 0
	c.TerminalEcho = func(on bool) func() {
		if !on {
			offs++
		}

		return func() {}
	}

	buf.Reset()

	for _, line := range []string{"SET PASSWORD", "SET PASSWORD"} {
		if err := d.Dispatch(line); err != nil {
			buf.WriteString("%" + err.Error() + "\n")
		}
	}

	out := buf.String()
	want := "Old password: New password: Verification: " +
		"Old password: New password: Verification: " +
		"%SET-F-PWDNOTVAL, old password validation error; password not changed\n"

	if out != want {
		t.Errorf("SET PASSWORD's output:\n%q\nwant\n%q", out, want)
	}

	if offs != 6 {
		t.Errorf("the echo was turned off %d times, not 6", offs)
	}

	f, err := c.RTL.System.Authorization()
	if err != nil {
		t.Fatal(err)
	}

	rec, ok := f.Find("SYSTEM")
	if !ok {
		t.Fatal("no SYSTEM")
	}

	if ok, err := uaf.CheckPassword(rec.Password, "FIRSTPW1"); !ok || err != nil {
		t.Errorf("SYSTEM's password: %v, %v", ok, err)
	}
}
