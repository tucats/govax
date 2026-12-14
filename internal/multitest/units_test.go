package multitest_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// alice and bob are two accounts in one UIC group.
var (
	alice = corevms.UserAccount{Name: "ALICE", UIC: 0o200<<16 | 0o1}
	bob   = corevms.UserAccount{Name: "BOB", UIC: 0o200<<16 | 0o2}
)

// TestIdleUnits is the terminal units' device records before anyone logs
// in: one per unit of the limit, each as VMS 7.1 showed an idle DZ line
// (testdata/usr144's case D04), and SHOW DEVICE's look at them.
func TestIdleUnits(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Limit: 3})

	if got := strings.Join(s.C.RTL.System.Units(), ","); got != "TTA0,TTA1,TTA2" {
		t.Errorf("units %s, want TTA0,TTA1,TTA2", got)
	}

	items := []struct{ item, want string }{
		{"DEVCLASS", "66"},
		{"DEVTYPE", "0"},
		{"DEVBUFSIZ", "80"},
		{"DEVCHAR", fmt.Sprint(0x0C040007)},
		{"DEVDEPEND", fmt.Sprint(0x180012A0)},
		{"DEVDEPEND2", fmt.Sprint(0x00001002)},
		{"PID", ""},
	}

	for _, it := range items {
		got := s.Dispatch(fmt.Sprintf(`WRITE SYS$OUTPUT "[", F$GETDVI("TTA2","%s"), "]"`, it.item))
		if want := "[" + it.want + "]\n"; got != want {
			t.Errorf("TTA2's %s: %q, want %q", it.item, got, want)
		}
	}

	out := s.Dispatch("SHOW DEVICE TTA")
	for _, unit := range []string{"TTA0:", "TTA1:", "TTA2:"} {
		if !strings.Contains(out, unit) {
			t.Errorf("SHOW DEVICE TTA lacks %s:\n%s", unit, out)
		}
	}

	if strings.Contains(out, "TTA3:") {
		t.Errorf("SHOW DEVICE TTA shows a unit past the limit:\n%s", out)
	}

	// A device's full name finds it, and one that isn't there leaves
	// $STATUS at SS$_NOSUCHDEV.
	if out := s.Dispatch("SHOW DEVICE/FULL _GOVAX$TTA1:"); !strings.Contains(out, "TTA1") || strings.Contains(out, "NOSUCHDEV") {
		t.Errorf("SHOW DEVICE/FULL _GOVAX$TTA1: wrote\n%s", out)
	}

	s.Dispatch("SHOW DEVICE/FULL XYZ9:")

	if got := s.Dispatch(`WRITE SYS$OUTPUT F$MESSAGE($STATUS)`); !strings.Contains(got, "NOSUCHDEV") {
		t.Errorf("$STATUS after SHOW DEVICE of no device: %s", got)
	}
}

// TestLoginUnits is the units logins take: the lowest free, each with its
// session's master as owner and a driven terminal's type; the process
// names, the username unless it is taken in the group, then the unit's
// name; and the refusal when no unit is free.
func TestLoginUnits(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Limit: 3, Accounts: []corevms.UserAccount{alice, bob}})

	var lines []*multitest.Line

	for _, user := range []string{"ALICE", "BOB", "ALICE"} {
		l, err := s.Login(user)
		if err != nil {
			t.Fatalf("login %s: %v", user, err)
		}

		lines = append(lines, l)
	}

	for i, want := range []struct{ unit, name string }{{"TTA0", "ALICE"}, {"TTA1", "BOB"}, {"TTA2", "_TTA2:"}} {
		p := lines[i].Env.Process

		if got := lines[i].Terminal().Device(); got != want.unit {
			t.Errorf("login %d is on %s, want %s", i, got, want.unit)
		}

		if p.Name != want.name {
			t.Errorf("login %d is named %q, want %q", i, p.Name, want.name)
		}

		if p.Terminal != want.unit+":" {
			t.Errorf("login %d's terminal is %q", i, p.Terminal)
		}

		if got := s.Dispatch(`WRITE SYS$OUTPUT F$GETDVI("` + want.unit + `","PID")`); got != fmt.Sprintf("%08X\n", p.PID) {
			t.Errorf("%s's owner %q, want %08X", want.unit, got, p.PID)
		}

		if got := s.Dispatch(`WRITE SYS$OUTPUT F$GETDVI("` + want.unit + `","DEVTYPE")`); got != "96\n" {
			t.Errorf("%s's type %q, want 96 (VT100)", want.unit, got)
		}

		if p.CreateFlags != 0x400 {
			t.Errorf("login %d's CREPRC_FLAGS %#x, want %%X400", i, p.CreateFlags)
		}
	}

	_, err := s.Login("BOB")

	var le *corevms.LoginError
	if !errors.As(err, &le) || le.Error() != "LOGIN-F-EXQUOTA, maximum number of users exceeded - try again later" {
		t.Fatalf("a fourth login: %v", err)
	}

	if n := len(s.C.RTL.Processes()); n != 4 {
		t.Errorf("%d processes, want process 1 and 3 logins", n)
	}
}

// TestWebUnits is a browser's units (docs/planning/PHASE-179 - web
// terminal plan and server.md, Decision 6): TTW0 and on, idle until a
// web login takes the lowest free one, apart from the units SSH's
// logins take; SHOW DEVICE lists them; and a web login with none free
// is refused as any login is, though the interactive limit (4 units and
// the console: 5) has room.
func TestWebUnits(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Limit: 4, WebUnits: 2, Accounts: []corevms.UserAccount{alice, bob}})

	if got := strings.Join(s.C.RTL.System.WebUnits(), ","); got != "TTW0,TTW1" {
		t.Errorf("web units %s, want TTW0,TTW1", got)
	}

	if out := s.Dispatch("SHOW DEVICE TTW"); !strings.Contains(out, "TTW0:") || !strings.Contains(out, "TTW1:") {
		t.Errorf("SHOW DEVICE TTW:\n%s", out)
	}

	web, err := s.LoginWeb("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	ssh, err := s.Login("BOB")
	if err != nil {
		t.Fatal(err)
	}

	web2, err := s.LoginWeb("BOB")
	if err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct {
		line *multitest.Line
		unit string
	}{{web, "TTW0"}, {ssh, "TTA0"}, {web2, "TTW1"}} {
		if got := c.line.Terminal().Device(); got != c.unit {
			t.Errorf("%s's login is on %s, want %s", c.line.Env.Process.Name, got, c.unit)
		}
	}

	if got := s.Dispatch(`WRITE SYS$OUTPUT F$GETDVI("TTW1","DEVTYPE")`); got != "96\n" {
		t.Errorf("TTW1's type %q, want 96 (VT100)", got)
	}

	_, err = s.LoginWeb("ALICE")

	var le *corevms.LoginError
	if !errors.As(err, &le) || !strings.Contains(le.Error(), "EXQUOTA") {
		t.Fatalf("a third web login: %v, want EXQUOTA", err)
	}
}

// TestUnitLetters: the units SetTerminalUnits makes stop at TTV7, the
// largest vax.multiuser.maxusers (176), so a controller letter is always
// a letter and TTW stays the browsers'.
func TestUnitLetters(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Limit: 2})
	sys := s.C.RTL.System

	sys.SetTerminalUnits(300)

	units := sys.Units()
	if len(units) != 176 || units[8] != "TTB0" || units[175] != "TTV7" {
		t.Errorf("%d units, the 9th %s, the last %s; want 176, TTB0, TTV7", len(units), units[8], units[len(units)-1])
	}
}
