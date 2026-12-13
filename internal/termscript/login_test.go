package termscript

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// The tests of LOGIN, LOGOUT, TYPE PASSWORD, and FAIL (login.go). The
// expected lists, keys, and captures were worked out by hand from
// vms.inc's procedures and login.go's comment before the first run.

// testPasswords is a Passwords over a map, recording each account used.
type testPasswords struct {
	held map[string]string
	used []string
}

func (p *testPasswords) Use(account string, fn func(plain []byte)) error {
	pw, ok := p.held[account]
	if !ok {
		return errors.New("no password is held for " + account)
	}

	p.used = append(p.used, account)
	fn([]byte(pw))

	return nil
}

// texts are the statements' labels and texts, one string each.
func texts(sts []*Statement) []string {
	out := make([]string, len(sts))
	for i, st := range sts {
		out[i] = st.Label + " " + st.Text
	}

	return out
}

// TestLoginExpand: LOGIN and LOGOUT as vms.inc's dialogs, each part a
// call labelled under the statement, the state's statements after each
// part, and the accounts whose passwords the run needs.
func TestLoginExpand(t *testing.T) {
	t.Parallel()

	sc, err := loadWith("test.connection", testConnection, "LOGIN system\nLOGOUT\n")
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		"1 LOGIN system",
		"1.1 LOGOUT_DIALOG INTERRUPT YES",
		"1.1.2 KEY CTRL/Y",
		`1.1.3 WAIT "<NUL>" TIMEOUT 60`,
		`1.1.5 TYPE "LOGOUT"`,
		`1.1.6 WAIT "logged out at" TIMEOUT 60`,
		"1 ! logged out",
		"1.2 LOGIN_DIALOG SYSTEM",
		`1.2.1 SEND "<CR>"`,
		`1.2.2 WAIT "Username: " TIMEOUT 60`,
		`1.2.3 TYPE "SYSTEM"`,
		`1.2.4 WAIT "Password: " TIMEOUT 30`,
		"1.2.5 TYPE PASSWORD SYSTEM",
		"1.2.6 WAIT FIRST TIMEOUT 120",
		`1.2.7 WHEN "<NUL>"`,
		`1.2.8 WHEN "User authorization failure"`,
		`1.2.9 FAIL "VMS refused the login as SYSTEM: User authorization failure"`,
		`1.2.10 WHEN "New password:"`,
		`1.2.11 FAIL "SYSTEM's password has expired, and VMS asks for a new one"`,
		"1.2.12 END WAIT",
		"1 ! logged in as SYSTEM",
		"2 LOGOUT",
		"2.1 LOGOUT_DIALOG",
		`2.1.5 TYPE "LOGOUT"`,
		`2.1.6 WAIT "logged out at" TIMEOUT 60`,
		"2 ! logged out",
	}

	if got := texts(sc.Statements); !slices.Equal(got, want) {
		t.Errorf("expanded:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	if got := sc.Passwords(); !slices.Equal(got, []string{"SYSTEM"}) {
		t.Errorf("Passwords() = %v", got)
	}

	if sc.loggedIn != "" {
		t.Errorf("logged in as %q from the start", sc.loggedIn)
	}

	// A connection's own dialogs replace vms.inc's, and its TYPE
	// PASSWORDs (CONNECT's too) count, in the order they run.
	conn := `PROCEDURE LOGIN_DIALOG who
    WAIT "login: "
    TYPE "<$who>"
    TYPE PASSWORD <$who>
END PROCEDURE
PROCEDURE LOGOUT_DIALOG INTERRUPT=NO
    TYPE "BYE"
END PROCEDURE
CONNECTION own
    TRANSPORT COMMAND "x"
    CONNECT
        TYPE PASSWORD OPERATOR
    END CONNECT
END CONNECTION
`

	sc, err = loadWith("own.connection", conn, "LOGIN TESTER\nLOGIN SYSTEM\n")
	if err != nil {
		t.Fatal(err)
	}

	if got := sc.Passwords(); !slices.Equal(got, []string{"OPERATOR", "TESTER", "SYSTEM"}) {
		t.Errorf("own dialogs: Passwords() = %v", got)
	}

	if got := texts(sc.Statements)[:5]; !slices.Equal(got, []string{
		"1 LOGIN TESTER", "1.1 LOGOUT_DIALOG INTERRUPT YES", `1.1.1 TYPE "BYE"`, "1 ! logged out", "1.2 LOGIN_DIALOG TESTER",
	}) {
		t.Errorf("own dialogs: %q", got)
	}
}

// TestLoginLoggedIn: at govax's console (Console, no connection, or a
// TRANSPORT GOVAX connection) and on a connection that logs in itself,
// LOGIN of its account is the statement alone, and LOGOUT waits for the
// session's end; another account is refused.
func TestLoginLoggedIn(t *testing.T) {
	t.Parallel()

	sc, err := ParseWith("t.script", "LOGIN SYSTEM\nLOGOUT\n", LoadOptions{Console: "system", Include: noHostFiles})
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		"1 LOGIN SYSTEM",
		"2 LOGOUT",
		`2.1 TYPE "LOGOUT"`,
		"2.2 WAIT END TIMEOUT 60",
		"2 ! logged out",
	}

	if got := texts(sc.Statements); !slices.Equal(got, want) {
		t.Errorf("at the console:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	if sc.loggedIn != "SYSTEM" || len(sc.Passwords()) != 0 {
		t.Errorf("at the console: logged in as %q, passwords %v", sc.loggedIn, sc.Passwords())
	}

	govax, _ := LibraryConnection("govax")

	sc, err = ParseWith("t.script", "LOGIN TESTER\n", LoadOptions{Console: "TESTER", Connection: govax, Include: noHostFiles})
	if err != nil || sc.loggedIn != "TESTER" || len(sc.Statements) != 1 {
		t.Errorf("TRANSPORT GOVAX as TESTER: %v", err)
	}

	// ssh-govax: logged in as its ACCOUNT, its CONNECT typing the password.
	ssh, _ := LibraryConnection("ssh-govax")

	sc, err = ParseWith("t.script", "LOGIN SYSTEM\n", LoadOptions{Connection: ssh, Include: noHostFiles})
	if err != nil || sc.loggedIn != "SYSTEM" || !slices.Equal(sc.Passwords(), []string{"SYSTEM"}) {
		t.Errorf("ssh-govax: %v", err)
	}
}

// TestLoginErrors: what loading refuses.
func TestLoginErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name, conn, script string
		console            string
		line               int
		reason             string
	}{
		{"no name", testConnection, "LOGIN\n", "", 1,
			"LOGIN is followed by a VMS user name: 1 to 12 letters, digits, _, and $"},
		{"a long name", testConnection, "LOGIN ABCDEFGHIJKLM\n", "", 1,
			"LOGIN is followed by a VMS user name: 1 to 12 letters, digits, _, and $"},
		{"LOGOUT's word", testConnection, "LOGOUT NOW\n", "", 1, "LOGOUT stands alone on its line"},
		{"not an ACCOUNT", testConnection, "\nLOGIN FIELD\n", "", 2,
			"the connection test may log in as SYSTEM and TESTER (its ACCOUNT lines), not FIELD"},
		{"TYPE PASSWORD in a script", testConnection, "TYPE PASSWORD SYSTEM\n", "", 1,
			"TYPE PASSWORD types a password, and only a login dialog may: it stands in a connection file or in govax's library's vms.inc"},
		{"TYPE PASSWORD in a script's procedure", "",
			"PROCEDURE P\n    TYPE PASSWORD SYSTEM\nEND PROCEDURE\nP\n", "", 2,
			"TYPE PASSWORD types a password, and only a login dialog may: it stands in a connection file or in govax's library's vms.inc (in procedure P, called from line 4 of probe.script)"},
		{"TYPE PASSWORD's name", "CONNECTION c\n    TRANSPORT COMMAND \"x\"\n    CONNECT\n        TYPE PASSWORD \"SYSTEM\"\n    END CONNECT\nEND CONNECTION\n",
			"", "", 4, "TYPE PASSWORD needs a VMS user name, 1 to 12 letters, digits, _, and $, not a string here"},
		{"another account at the console", "", "LOGIN TESTER\n", "SYSTEM", 1,
			"govax's console is logged in as SYSTEM when it boots, and a script can't log in as TESTER there"},
		{"another account on ssh", "CONNECTION s\n    TRANSPORT COMMAND \"ssh\"\n    LOGGED IN\n    ACCOUNT SYSTEM\n    ACCOUNT TESTER\nEND CONNECTION\n",
			"LOGIN TESTER\n", "", 1, "the connection s logs in itself, as SYSTEM, and a script can't log in as TESTER there"},
		{"logged in, no ACCOUNT", "CONNECTION s\n    TRANSPORT COMMAND \"ssh\"\n    LOGGED IN\nEND CONNECTION\n",
			"LOGOUT\n", "", 1, "the connection s logs in itself (LOGGED IN) and names no ACCOUNT it logs in as, so LOGOUT can't be used with it"},
		{"one dialog", "", "PROCEDURE LOGIN_DIALOG A\n    TYPE \"<$A>\"\nEND PROCEDURE\nLOGIN X\n", "", 4,
			"LOGIN_DIALOG is defined at line 1 of probe.script, but not LOGOUT_DIALOG: a connection or a script that replaces the login dialogs defines both"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			opts := LoadOptions{Include: noHostFiles, Console: tc.console}

			file := "c.connection"
			if tc.conn != "" {
				if strings.Contains(tc.conn, "CONNECTION s\n") {
					file = "s.connection"
				}

				if tc.conn == testConnection {
					file = "test.connection"
				}

				opts.Connection = &ConnectionFile{Name: file, Src: tc.conn}
			}

			_, err := ParseWith("probe.script", tc.script, opts)

			var se *SyntaxError
			if !errors.As(err, &se) {
				t.Fatalf("got %v, want a syntax error", err)
			}

			if se.Line != tc.line || se.Reason != tc.reason {
				t.Errorf("line %d: %s\nwant line %d: %s", se.Line, se.Reason, tc.line, tc.reason)
			}
		})
	}
}

// vmsCues is a fake VMS's console for the login tests: each login and
// logout as conn177 recorded them, shortened.
func vmsCues() []cue {
	login := func(name string) []cue {
		return []cue{
			{on: "\r", send: "\a\n  Welcome\r\n\r\n\rUsername: "},
			{on: name + "\r", send: name + "\r\n\rPassword: "},
			{on: "\r", send: "\r\n  Last login\r\n\r\x00$ "},
		}
	}

	var cues []cue

	cues = append(cues, login("SYSTEM")...)
	cues = append(cues, cue{on: "SHOW DEFAULT\r", send: "SHOW DEFAULT\r\n  SYS$SYSROOT:[SYSMGR]\r\n\r\x00$ "})
	cues = append(cues, cue{on: "\x19", send: "\r\x1b7 Interrupt \x1b8\r\n\r\n\r\x00$ "})
	cues = append(cues, cue{on: "LOGOUT\r", send: "LOGOUT\r\n\r  SYSTEM       logged out at 13-DEC-2026 10:00:00.00\r"})
	cues = append(cues, login("TESTER")...)
	cues = append(cues, cue{on: "LOGOUT\r", send: "LOGOUT\r\n\r  TESTER       logged out at 13-DEC-2026 10:01:00.00\r"})

	return cues
}

// TestLoginRun: a run through vms.inc's dialogs at a fake VMS: LOGIN,
// LOGIN of the same account (nothing), LOGIN of another (LOGOUT first,
// from wherever, with Ctrl/Y), LOGOUT, and LOGOUT again (nothing). The
// passwords are typed and never in the capture.
func TestLoginRun(t *testing.T) {
	t.Parallel()

	sc, err := loadWith("test.connection", "CONNECTION test\n    TRANSPORT COMMAND \"x\"\n    ACCOUNT SYSTEM\n    ACCOUNT TESTER\nEND CONNECTION\n",
		"LOGIN SYSTEM\nTYPE \"SHOW DEFAULT\"\nSYNC \"<NUL>$ \"\nLOGIN SYSTEM\nLOGIN TESTER\nLOGOUT\nLOGOUT\n")
	if err != nil {
		t.Fatal(err)
	}

	f := newFake("", false, vmsCues()...)
	pw := &testPasswords{held: map[string]string{"SYSTEM": "MANAGER7", "TESTER": "Q9TESTER"}}
	sess := NewSession(blindTerm{f}, Options{Name: "probe.script", Passwords: pw})

	res := sc.Run(sess)
	if !res.OK() {
		t.Fatalf("failures: %+v\n%s", res.Failures, res.Capture)
	}

	if got, want := f.typed(), "\rSYSTEM\rMANAGER7\rSHOW DEFAULT\r\x19LOGOUT\r\rTESTER\rQ9TESTER\rLOGOUT\r"; got != want {
		t.Errorf("typed %q\nwant  %q", got, want)
	}

	if !slices.Equal(pw.used, []string{"SYSTEM", "TESTER"}) || sess.LoggedIn() != "" {
		t.Errorf("passwords used %v, logged in as %q", pw.used, sess.LoggedIn())
	}

	for _, secret := range []string{"MANAGER7", "Q9TESTER"} {
		if strings.Contains(res.Capture, secret) {
			t.Errorf("the capture holds the password %s:\n%s", secret, res.Capture)
		}
	}

	for _, note := range []string{
		"# 1 LOGIN SYSTEM\n",
		"# 1.2 LOGIN_DIALOG SYSTEM\n",
		"# 1.2.5 TYPE PASSWORD SYSTEM\n",
		"# 4 LOGIN SYSTEM\n# logged in as SYSTEM already\n# 5 LOGIN TESTER\n# 5.1 LOGOUT_DIALOG INTERRUPT YES\n",
		"# 5.2.5 TYPE PASSWORD TESTER\n",
		"# 6 LOGOUT\n# 6.1 LOGOUT_DIALOG\n",
		"# 7 LOGOUT\n# not logged in\n",
	} {
		if !strings.Contains(res.Capture, note) {
			t.Errorf("the capture has no %q:\n%s", note, res.Capture)
		}
	}

	// The first LOGIN, not logged in, ran no logout.
	if strings.Contains(res.Capture, "# 1.1 ") {
		t.Errorf("the first LOGIN logged out:\n%s", res.Capture)
	}
}

// TestLoginFailures: a refused password fails the dialog, and the session
// isn't logged in; TYPE PASSWORD with no password held fails.
func TestLoginFailures(t *testing.T) {
	t.Parallel()

	sc, err := loadWith("test.connection", "CONNECTION test\n    TRANSPORT COMMAND \"x\"\nEND CONNECTION\n", "LOGIN SYSTEM\n")
	if err != nil {
		t.Fatal(err)
	}

	f := newFake("", false,
		cue{on: "\r", send: "\rUsername: "},
		cue{on: "SYSTEM\r", send: "SYSTEM\r\n\rPassword: "},
		cue{on: "\r", send: "\r\nUser authorization failure\r\n"})
	sess := NewSession(blindTerm{f}, Options{Name: "probe.script", Passwords: &testPasswords{held: map[string]string{"SYSTEM": "WRONG"}}})

	res := sc.Run(sess)
	if len(res.Failures) != 1 || res.Failures[0].Label != "1.2.9" ||
		res.Failures[0].Reason != "VMS refused the login as SYSTEM: User authorization failure" || sess.LoggedIn() != "" {
		t.Errorf("a refused password: %+v, logged in as %q", res.Failures, sess.LoggedIn())
	}

	f = newFake("", false,
		cue{on: "\r", send: "\rUsername: "},
		cue{on: "SYSTEM\r", send: "SYSTEM\r\n\rPassword: "})
	sess = NewSession(blindTerm{f}, Options{Name: "probe.script"})

	res = sc.Run(sess)
	if len(res.Failures) != 1 || res.Failures[0].Label != "1.2.5" || res.Failures[0].Reason != "the run holds no password for SYSTEM" {
		t.Errorf("no password: %+v", res.Failures)
	}
}

// TestLoginConsole: at a terminal that knows when DCL reads, LOGIN of
// the console's account waits for the read; LOGOUT types LOGOUT and
// waits for the end.
func TestLoginConsole(t *testing.T) {
	t.Parallel()

	sc, err := ParseWith("t.script", "LOGIN SYSTEM\nLOGOUT\n", LoadOptions{Console: "SYSTEM", Include: noHostFiles})
	if err != nil {
		t.Fatal(err)
	}

	f := newFake("\r\x00$ ", true, cue{on: "LOGOUT\r", send: "LOGOUT\r\n", end: true})

	res := sc.Run(NewSession(f, Options{Name: "t.script"}))
	if !res.OK() || f.typed() != "LOGOUT\r" {
		t.Errorf("at the console: typed %q, %+v\n%s", f.typed(), res.Failures, res.Capture)
	}

	if !strings.Contains(res.Capture, "# 1 LOGIN SYSTEM\n") || !strings.Contains(res.Capture, "# 2.2 WAIT END TIMEOUT 60\n") {
		t.Errorf("the capture:\n%s", res.Capture)
	}
}

// TestFail: FAIL is a failure with its text, and SET FAILURE CONTINUE
// goes on after it.
func TestFail(t *testing.T) {
	t.Parallel()

	sc, err := Parse("t.script", "SET FAILURE CONTINUE\nFAIL \"it went wrong<CR>\"\nTYPE \"ON\"\n")
	if err != nil {
		t.Fatal(err)
	}

	f := newFake("", false)

	res := sc.Run(NewSession(f, Options{Name: "t.script"}))
	if len(res.Failures) != 1 || res.Failures[0].Line != 2 || res.Failures[0].Reason != "it went wrong\r" || f.typed() != "ON\r" {
		t.Errorf("FAIL: %+v, typed %q", res.Failures, f.typed())
	}

	if _, err := Parse("t.script", "FAIL\n"); err == nil {
		t.Error("FAIL with no reason was taken")
	}
}
