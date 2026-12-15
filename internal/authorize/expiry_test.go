package authorize

import (
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/security"
	"github.com/tucats/govax/internal/uaf"
)

// expiryRunner runs one-command AUTHORIZE sessions on store, each at the
// time *now says, and returns what each wrote.
func expiryRunner(store *memoryStore, now *time.Time) func(string) string {
	return func(command string) string {
		var out strings.Builder

		u := &Utility{
			Store: store, Credentials: security.SystemCredentials(), Out: &out,
			Now: func() time.Time { return *now },
		}
		u.Run(command)

		return out.String()
	}
}

// reportLine is the line of SHOW's full report that starts with prefix.
func reportLine(t *testing.T, report, prefix string) string {
	t.Helper()

	for _, line := range strings.Split(report, "\n") {
		if strings.HasPrefix(line, prefix) {
			return line
		}
	}

	t.Errorf("no %q line in\n%s", prefix, report)

	return ""
}

// TestExpiryQualifiers replays Phase 153's probe's P153Q, PWD153.COM's
// MODIFYs of one account (testdata/pwd153/vax/pwd153.raw): the minimum,
// the lifetime and NONE, an expiration and /NOEXPIRATION, values VMS 7.1
// called IVVALU, /PWDEXPIRED and /NOPWDEXPIRED alone, and /PASSWORD under
// the minimum, with and without /NOPWDEXPIRED, and SHOW's two lines.
func TestExpiryQualifiers(t *testing.T) {
	now := time.Date(2026, 12, 7, 14, 14, 14, 0, time.Local)
	store := &memoryStore{f: uaf.Default()}
	run := expiryRunner(store, &now)

	const (
		updated = "%UAF-I-MDFYMSG, user record(s) updated\n"
		short   = "%UAF-I-PWDLESSMIN, new password is shorter than minimum password length\n"
		ivvalu  = "%CLI-W-IVVALU, invalid value syntax - see command documentation\n"
	)

	run("ADD P153Q/UIC=[153,14]/PASSWORD=QQ7ZK3WX9P")

	q := func() *uaf.Record {
		r, _ := store.f.Find("P153Q")

		return r
	}

	if r := q(); !r.PasswordPreExpired || r.PasswordLifetime != uaf.Lifetime(90*24*time.Hour) || r.PasswordMinimum != 6 {
		t.Errorf("ADD gave %+v", *r)
	}

	steps := []struct {
		command, want string
		check         func(*uaf.Record) bool
	}{
		{"MODIFY P153Q/PWDMINIMUM=12", updated, func(r *uaf.Record) bool { return r.PasswordMinimum == 12 }},
		{"MODIFY P153Q/PWDLIFETIME=0", updated, func(r *uaf.Record) bool { return r.PasswordLifetime == 0 }},
		{"MODIFY P153Q/PWDLIFETIME=\"4-23:00\"", updated, func(r *uaf.Record) bool { return r.PasswordLifetime == uaf.Lifetime(119*time.Hour) }},
		{"MODIFY P153Q/EXPIRATION=31-DEC-2030", updated, func(r *uaf.Record) bool {
			return r.Expiration.Equal(time.Date(2030, 12, 31, 0, 0, 0, 0, time.Local))
		}},
		{"MODIFY P153Q/NOEXPIRATION/NOPWDLIFETIME", updated, func(r *uaf.Record) bool { return r.Expiration.IsZero() && r.PasswordLifetime == 0 }},
		{"MODIFY P153Q/PWDLIFETIME=FROB", ivvalu, nil},
		{"MODIFY P153Q/EXPIRATION=FROB", ivvalu, nil},
		{"MODIFY P153Q/PWDEXPIRED", updated, func(r *uaf.Record) bool { return r.PasswordPreExpired }},
		{"MODIFY P153Q/NOPWDEXPIRED", updated, func(r *uaf.Record) bool { return !r.PasswordPreExpired }},
		{"MODIFY P153Q/PASSWORD=QR7ZK3WX9P", short + updated, func(r *uaf.Record) bool { return r.PasswordPreExpired }},
	}

	for _, s := range steps {
		if out := run(s.command); out != s.want {
			t.Errorf("%s said\n%s\nwant\n%s", s.command, out, s.want)
		}

		if s.check != nil && !s.check(q()) {
			t.Errorf("after %s, %+v", s.command, *q())
		}
	}

	// SHOW, as VMS 7.1 showed P153Q then.
	show := run("SHOW P153Q")
	for prefix, want := range map[string]string{
		"Expiration:":  "Expiration:            (none)    Pwdminimum: 12   Login Fails:     0",
		"Pwdlifetime:": "Pwdlifetime:           (none)    Pwdchange:      (pre-expired) ",
	} {
		if got := reportLine(t, show, prefix); got != want {
			t.Errorf("SHOW's line\n got %q\nwant %q", got, want)
		}
	}

	if out := run("MODIFY P153Q/PASSWORD=QS7ZK3WX9P/NOPWDEXPIRED"); out != short+updated {
		t.Errorf("/PASSWORD/NOPWDEXPIRED said\n%s", out)
	}

	if got, want := reportLine(t, run("SHOW P153Q"), "Pwdlifetime:"), "Pwdlifetime:           (none)    Pwdchange:   7-DEC-2026 14:14 "; got != want {
		t.Errorf("SHOW's line\n got %q\nwant %q", got, want)
	}
}

// TestExpiryReport: SHOW's lines for a lifetime and an expiration (the
// probe's P153C and P153E), and the brief report's "Expired" (P153C's).
func TestExpiryReport(t *testing.T) {
	now := time.Date(2026, 12, 7, 14, 14, 14, 0, time.Local)
	store := &memoryStore{f: uaf.Default()}
	run := expiryRunner(store, &now)

	run("ADD P153C/UIC=[153,4]/PASSWORD=CQ7ZK3WX9P/NOPWDEXPIRED/FLAGS=NODISUSER/EXPIRATION=1-JAN-2001")
	run(`ADD P153E/UIC=[153,6]/PASSWORD=EQ7ZK3WX9P/NOPWDEXPIRED/PWDLIFETIME="4-23:00"/FLAGS=NODISUSER`)
	run("ADD P153G/UIC=[153,15]/PASSWORD=GQ7ZK3WX9P/NOPWDEXPIRED/PWDLIFETIME=\"0-00:02\"/FLAGS=NODISUSER")

	c := run("SHOW P153C")
	if got, want := reportLine(t, c, "Expiration:"), "Expiration:  1-JAN-2001 00:00    Pwdminimum:  6   Login Fails:     0"; got != want {
		t.Errorf("P153C's line\n got %q\nwant %q", got, want)
	}

	if got, want := reportLine(t, c, "Pwdlifetime:"), "Pwdlifetime:         90 00:00    Pwdchange:   7-DEC-2026 14:14 "; got != want {
		t.Errorf("P153C's line\n got %q\nwant %q", got, want)
	}

	if got, want := reportLine(t, run("SHOW P153E"), "Pwdlifetime:"), "Pwdlifetime:          4 23:00    Pwdchange:   7-DEC-2026 14:14 "; got != want {
		t.Errorf("P153E's line\n got %q\nwant %q", got, want)
	}

	if got, want := reportLine(t, run("SHOW P153G"), "Pwdlifetime:"), "Pwdlifetime:          0 00:02    Pwdchange:   7-DEC-2026 14:14 "; got != want {
		t.Errorf("P153G's line\n got %q\nwant %q", got, want)
	}

	brief := run("SHOW P153*/BRIEF")
	for _, want := range []string{
		"                     P153C           [153,4]               Normal  4 Expired",
		"                     P153E           [153,6]               Normal  4 [USER]",
	} {
		if !strings.Contains(brief, want+"\n") {
			t.Errorf("no %q in\n%s", want, brief)
		}
	}
}

// TestShortPasswordOnAdd: ADD and COPY take a password under the minimum
// with PWDLESSMIN ahead of their own message (unconfirmed: the probe
// asked MODIFY only), and a password the minimum allows says nothing.
func TestShortPasswordOnAdd(t *testing.T) {
	now := time.Date(2026, 12, 7, 14, 14, 14, 0, time.Local)
	store := &memoryStore{f: uaf.Default()}
	run := expiryRunner(store, &now)

	if out := run("ADD SHORTPW/UIC=[300,1]/PASSWORD=ABC"); !strings.HasPrefix(out, "%UAF-I-PWDLESSMIN, new password is shorter than minimum password length\n%UAF-I-ADDMSG, ") {
		t.Errorf("ADD said\n%s", out)
	}

	if out := run("ADD LONGPW/UIC=[300,2]/PASSWORD=ABCDEF"); strings.Contains(out, "PWDLESSMIN") {
		t.Errorf("ADD said\n%s", out)
	}

	if out := run("COPY LONGPW COPYPW/UIC=[300,3]/PASSWORD=ABCDEFG/PWDMINIMUM=8"); !strings.HasPrefix(out, "%UAF-I-PWDLESSMIN, new password is shorter than minimum password length\n%UAF-I-COPMSG, ") {
		t.Errorf("COPY said\n%s", out)
	}
}

// TestLoginFailsReport: SHOW's "Login Fails" is the account's count of
// failed logins (testdata/fit184's capture: "Login Fails:     2" after
// F01's two failures).
func TestLoginFailsReport(t *testing.T) {
	now := time.Date(2026, 12, 14, 20, 0, 0, 0, time.Local)
	store := &memoryStore{f: uaf.Default()}
	run := expiryRunner(store, &now)

	run("ADD F184/UIC=[176,4]/PASSWORD=F184R7KQ2W/NOPWDEXPIRED/FLAGS=NODISUSER")

	r, _ := store.f.Find("F184")
	r.LoginFailures = 3

	if got, want := reportLine(t, run("SHOW F184"), "Expiration:"), "Expiration:            (none)    Pwdminimum:  6   Login Fails:     3"; got != want {
		t.Errorf("SHOW's line\n got %q\nwant %q", got, want)
	}
}
