package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/uaf"
)

// withAuthorizationFile gives one test an authorization file of its own,
// put back when it ends.
func withAuthorizationFile(t *testing.T, path string) {
	t.Helper()

	saved := authorizationFile
	authorizationFile = path

	t.Cleanup(func() { authorizationFile = saved })
}

// TestRun_authorizationFile: the first start makes the file with SYSTEM
// and DEFAULT, mode 0600, and the System reads it; a file govax can't
// read stops startup with the file's name and the line.
func TestRun_authorizationFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "profile", "sysuaf.json")
	withAuthorizationFile(t, path)

	var buf bytes.Buffer
	if err := run(nil, 0, 0, &buf, emptyStdin(), nil); err != nil {
		t.Fatalf("run: %v\n%s", err, buf.String())
	}

	f, err := uaf.Load(path)
	if err != nil {
		t.Fatalf("the file wasn't made: %v", err)
	}

	if _, ok := f.Find("SYSTEM"); !ok {
		t.Error("no SYSTEM")
	}

	if _, ok := f.Find("DEFAULT"); !ok {
		t.Error("no DEFAULT")
	}

	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", info.Mode().Perm())
	}

	data, _ := os.ReadFile(path)
	bad := strings.Replace(string(data), `"TMPMBX"`, `"NOSUCHPRIV"`, 1)

	if err := os.WriteFile(path, []byte(bad), 0o600); err != nil {
		t.Fatal(err)
	}

	buf.Reset()

	err = run(nil, 0, 0, &buf, emptyStdin(), nil)

	var pe *uaf.ParseError
	if !errors.As(err, &pe) || pe.Line == 0 || !strings.Contains(err.Error(), path) {
		t.Errorf("run on a bad file = %v, want a ParseError naming %s and a line", err, path)
	}

	if strings.Contains(buf.String(), "STARTUP") {
		t.Errorf("startup went on:\n%s", buf.String())
	}
}

// withUser gives one test --user's account, put back when it ends.
func withUser(t *testing.T, name string) {
	t.Helper()

	saved := loginUser
	loginUser = name

	t.Cleanup(func() { loginUser = saved })
}

// oneShot runs command as govax's one-shot command and returns its
// output, failing the test if it fails.
func oneShot(t *testing.T, command string) string {
	t.Helper()

	var buf bytes.Buffer
	if err := run(nil, 0, 0, &buf, emptyStdin(), []string{command}); err != nil {
		t.Fatalf("%s: %v\n%s", command, err, buf.String())
	}

	return buf.String()
}

// TestRun_logIn: with a system volume SYSTEM's home is SYS$MANAGER,
// SYS$LOGIN and its kin in the job table and the default directory
// there; --user logs in as another account, with its UIC and privileges
// and the time of the login before; a disabled or missing account stops
// govax with LOGINOUT's message; and with no system volume SYSTEM stays
// where it was, as before accounts.
func TestRun_logIn(t *testing.T) {
	dir := t.TempDir()
	withAuthorizationFile(t, filepath.Join(dir, "sysuaf.json"))

	// No system volume (TestMain's): the host's directory, no SYS$LOGIN.
	if out := oneShot(t, "SHOW LOGICAL SYS$LOGIN"); !strings.Contains(out, "NOTRAN") {
		t.Errorf("SYS$LOGIN with no home:\n%s", out)
	}

	withSystemVolume(t, systemFlags{file: filepath.Join(dir, "govax-system.dsk")})

	if out := oneShot(t, "SHOW DEFAULT"); !strings.Contains(out, "SYS$SYSROOT:[SYSMGR]") {
		t.Errorf("SYSTEM's default directory:\n%s", out)
	}

	for name, want := range map[string]string{
		"SYS$LOGIN":        `"SYS$LOGIN" [exec] = "SYS$SYSROOT:[SYSMGR]" (LNM$JOB_`,
		"SYS$LOGIN_DEVICE": `"SYS$LOGIN_DEVICE" [exec] = "SYS$SYSROOT:" (LNM$JOB_`,
		"SYS$SCRATCH":      `"SYS$SCRATCH" [exec] = "SYS$SYSROOT:[SYSMGR]" (LNM$JOB_`,
		"SYS$DISK":         `"SYS$DISK" [exec] = "SYS$SYSROOT:" (LNM$PROCESS_TABLE)`,
	} {
		if out := oneShot(t, "SHOW LOGICAL/FULL "+name); !strings.Contains(out, want) {
			t.Errorf("no %s in:\n%s", want, out)
		}
	}

	var out string

	err := uaf.Update(authorizationFile, func(f *uaf.File) error {
		smith := uaf.DefaultRecord()
		smith.Username, smith.Flags, smith.Account = "SMITH", 0, "GOVAX"
		smith.UIC = uaf.NewUIC(0o300, 1)
		smith.Device, smith.Directory = "SYS$SYSROOT:", "[SYSMGR]"
		f.Put(smith)

		disabled := uaf.DefaultRecord()
		disabled.Username = "OFF"
		f.Put(disabled)

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	withUser(t, "smith")

	out = oneShot(t, `WRITE SYS$OUTPUT F$GETJPI("","USERNAME"),"/",F$GETJPI("","UIC"),"/",F$GETJPI("","ACCOUNT"),"/",F$GETJPI("","CURPRIV"),"/",F$GETJPI("","PRCLM")`)
	if !strings.Contains(out, "SMITH       /[SMITH]/GOVAX   /TMPMBX,NETMBX/2") {
		t.Errorf("SMITH's process:\n%s", out)
	}

	// The first login was recorded: the second reports it.
	out = oneShot(t, `WRITE SYS$OUTPUT F$GETJPI("","LAST_LOGIN_I")`)
	if strings.Contains(out, "1858") {
		t.Errorf("the last login wasn't recorded:\n%s", out)
	}

	f, err := uaf.Load(authorizationFile)
	if err != nil {
		t.Fatal(err)
	}

	if r, _ := f.Find("SMITH"); r.LastInteractive.IsZero() {
		t.Error("no login time in SMITH's record")
	}

	for user, want := range map[string]string{"OFF": "%LOGIN-F-DISUSER, account is disabled", "NOBODY": "%LOGIN-F-NOSUCHUSER"} {
		withUser(t, user)

		var buf bytes.Buffer

		err := run(nil, 0, 0, &buf, emptyStdin(), []string{"SHOW DEFAULT"})
		if err == nil || !strings.Contains(buf.String(), want) || strings.Contains(buf.String(), "SYSROOT") {
			t.Errorf("--user %s: %v\n%s", user, err, buf.String())
		}

		if reportFailure(&buf, err) != 1 {
			t.Errorf("--user %s's exit status", user)
		}
	}
}

// TestRun_startupProcedureAsSystem: vax.startup.procedure is part of the
// system's startup, run as SYSTEM before process 1 logs in as --user's
// account, so a privileged command in it works whoever logs in.
func TestRun_startupProcedureAsSystem(t *testing.T) {
	dir := t.TempDir()
	withAuthorizationFile(t, filepath.Join(dir, "sysuaf.json"))

	err := uaf.Update(authorizationFile, func(f *uaf.File) error {
		smith := uaf.DefaultRecord()
		smith.Username, smith.Flags, smith.UIC = "SMITH", 0, uaf.NewUIC(0o300, 1)
		f.Put(smith)

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	proc := filepath.Join(dir, "mystart.com")
	if err := os.WriteFile(proc, []byte(`$ WRITE SYS$OUTPUT "STARTUP AS ",F$GETJPI("","USERNAME"),F$PRIVILEGE("CMKRNL")`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	setConfig(t, "vax.startup.procedure", proc)
	withUser(t, "smith")

	out := oneShot(t, `WRITE SYS$OUTPUT "THEN ",F$GETJPI("","USERNAME"),F$PRIVILEGE("CMKRNL")`)

	if !strings.Contains(out, "STARTUP AS SYSTEM      TRUE") {
		t.Errorf("the startup procedure didn't run as SYSTEM:\n%s", out)
	}

	if !strings.Contains(out, "THEN SMITH       FALSE") {
		t.Errorf("the command didn't run as SMITH:\n%s", out)
	}
}

// session runs govax as an interactive session whose input is typed (not
// a terminal) and returns its output.
func session(t *testing.T, typed string) (string, error) {
	t.Helper()

	var buf bytes.Buffer
	err := run(nil, 0, 0, &buf, io.NopCloser(strings.NewReader(typed)), nil)

	return buf.String(), err
}

// TestRun_loginProcedures: a session runs the login procedures after
// the login, SYS$SYLOGIN and then SYS$LOGIN:LOGIN.COM; a one-shot command
// runs neither (docs/planning/PHASE-95 - authentication.md, Decision 8).
func TestRun_loginProcedures(t *testing.T) {
	dir := t.TempDir()
	withAuthorizationFile(t, filepath.Join(dir, "sysuaf.json"))
	withSystemVolume(t, systemFlags{file: filepath.Join(dir, "govax-system.dsk")})

	for name, text := range map[string]string{
		"sylogin.com": "$ LOGGED == \"SYLOGIN \" + F$STRING(F$ENVIRONMENT(\"DEPTH\"))\n",
		"login.com":   "$ LOGGED == LOGGED + \", LOGIN \" + F$STRING(F$ENVIRONMENT(\"DEPTH\"))\n",
	} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}

		oneShot(t, `COPY "`+path+`"/HOST SYS$MANAGER:`+strings.ToUpper(name))
	}

	out, err := session(t, "SHOW SYMBOL/GLOBAL LOGGED\n")
	if err != nil || !strings.Contains(out, `LOGGED == "SYLOGIN 2, LOGIN 1"`) {
		t.Errorf("the session's login procedures: %v\n%s", err, out)
	}

	var buf bytes.Buffer

	err = run(nil, 0, 0, &buf, emptyStdin(), []string{"SHOW SYMBOL/GLOBAL LOGGED"})
	if err == nil || !strings.Contains(err.Error()+buf.String(), "UNDSYM") {
		t.Errorf("a one-shot command ran the login procedures: %v\n%s", err, buf.String())
	}
}

// TestRun_password: an account with a password logs in at the console
// with nothing asked and nothing read, GOVAX_PASSWORD or not: a password
// guards remote logins alone.
func TestRun_password(t *testing.T) {
	dir := t.TempDir()
	withAuthorizationFile(t, filepath.Join(dir, "sysuaf.json"))

	hash, err := uaf.HashPassword("Secret")
	if err != nil {
		t.Fatal(err)
	}

	err = uaf.Update(authorizationFile, func(f *uaf.File) error {
		smith := uaf.DefaultRecord()
		smith.Username, smith.Flags, smith.UIC, smith.Password = "SMITH", 0, uaf.NewUIC(0o300, 1), hash
		f.Put(smith)

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	withUser(t, "smith")
	t.Setenv("GOVAX_PASSWORD", "wrong")

	out := oneShot(t, `WRITE SYS$OUTPUT F$GETJPI("","USERNAME")`)
	if !strings.Contains(out, "SMITH") || strings.Contains(out, "Password") || strings.Contains(out, "authorization failure") {
		t.Errorf("an account with a password:\n%s", out)
	}
}

// TestCheckConsoleAccount: a multiuser system's console account must be
// authorized SYSPRV or SETPRV, either one, whatever it has by default.
func TestCheckConsoleAccount(t *testing.T) {
	r := uaf.DefaultRecord()
	r.Username = "SMITH"

	if err := checkConsoleAccount(r); err == nil || !strings.Contains(err.Error(), "SMITH is authorized neither SYSPRV nor SETPRV") {
		t.Errorf("an account without SYSPRV or SETPRV: %v", err)
	}

	for _, names := range [][]string{{"SYSPRV"}, {"SETPRV"}, {"ALL"}} {
		privs, err := uaf.ParsePrivileges(names)
		if err != nil {
			t.Fatal(err)
		}

		r.Privileges = privs

		if err := checkConsoleAccount(r); err != nil {
			t.Errorf("%v: %v", names, err)
		}
	}

	if err := checkConsoleAccount(uaf.SystemRecord()); err != nil {
		t.Errorf("SYSTEM: %v", err)
	}
}

// TestRun_expiredPassword (docs/planning/PHASE-153 - password
// expiration.md, Decision 3): at the console, an account's expired
// password is changed before the login procedures, with no old password
// asked; an input that ends first abandons the login, which exits with
// status 1 and isn't recorded; a one-shot command asks nothing; and an
// expired account is refused with what VMS told its user.
func TestRun_expiredPassword(t *testing.T) {
	dir := t.TempDir()
	withAuthorizationFile(t, filepath.Join(dir, "sysuaf.json"))

	err := uaf.Update(authorizationFile, func(f *uaf.File) error {
		smith := uaf.DefaultRecord()
		smith.Username, smith.Flags, smith.UIC = "SMITH", 0, uaf.NewUIC(0o300, 1)
		smith.SetPasswordHash(mustHashPassword(t, "oldpass01"), time.Now(), uaf.PasswordChange{PreExpired: true})
		f.Put(smith)

		gone := uaf.DefaultRecord()
		gone.Username, gone.Flags, gone.UIC = "GONE", 0, uaf.NewUIC(0o300, 2)
		gone.Expiration = time.Now().Add(-time.Hour)
		f.Put(gone)

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	withUser(t, "smith")

	// A one-shot command: nothing asked.
	if out := oneShot(t, `WRITE SYS$OUTPUT F$GETJPI("","USERNAME")`); strings.Contains(out, "expired") {
		t.Errorf("a one-shot command asked for a new password:\n%s", out)
	}

	smith := func() uaf.Record {
		f, err := uaf.Load(authorizationFile)
		if err != nil {
			t.Fatal(err)
		}

		r, _ := f.Find("SMITH")

		return *r
	}

	before := smith()

	// The input ends at "Verification:": the login is abandoned.
	var buf bytes.Buffer

	err = run(nil, 0, 0, &buf, io.NopCloser(strings.NewReader("newpass01\n")), nil)
	if reportFailure(&buf, err) != 1 || !strings.Contains(buf.String(), "you must set a new password to log in") {
		t.Errorf("the abandoned login: %v\n%s", err, buf.String())
	}

	if after := smith(); !after.LastInteractive.Equal(before.LastInteractive) || !after.PasswordPreExpired {
		t.Errorf("the abandoned login changed the record: last login %v (was %v)", after.LastInteractive, before.LastInteractive)
	}

	// Too short, then the change, then a command.
	buf.Reset()

	typed := "abc\nabc\nnewpass01\nnewpass01\nWRITE SYS$OUTPUT \"IN AS \", F$GETJPI(\"\",\"USERNAME\")\n"
	if err := run(nil, 0, 0, &buf, io.NopCloser(strings.NewReader(typed)), nil); err != nil {
		t.Fatalf("%v\n%s", err, buf.String())
	}

	for _, want := range []string{
		"Password length must be between 6 and 32 characters; password not changed\nPlease try again or press <CTRL/Y> to abort login",
		"IN AS SMITH",
	} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("the change has no %q:\n%s", want, buf.String())
		}
	}

	if r := smith(); r.PasswordPreExpired {
		t.Error("SMITH's password is still pre-expired")
	} else if ok, _ := uaf.CheckPassword(r.Password, "NEWPASS01"); !ok {
		t.Error("SMITH's password isn't NEWPASS01")
	}

	withUser(t, "gone")
	buf.Reset()

	err = run(nil, 0, 0, &buf, emptyStdin(), []string{"SHOW DEFAULT"})
	if reportFailure(&buf, err) != 1 || !strings.Contains(buf.String(), "Your account has expired; contact your system manager") {
		t.Errorf("an expired account: %v\n%s", err, buf.String())
	}
}

func mustHashPassword(t *testing.T, pw string) string {
	t.Helper()

	h, err := uaf.HashPassword(pw)
	if err != nil {
		t.Fatal(err)
	}

	return h
}

// TestCheckLoginDisabledSystem: checkLogin, the boot's check at the
// console, lets a disabled SYSTEM in, its record keeping DISUSER so that
// govax can say so (docs/planning/PHASE-185 - console logins.md, D.6);
// another disabled account is refused as ever.
func TestCheckLoginDisabledSystem(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "sysuaf.json")

	f := uaf.Default()
	system, _ := f.Find("SYSTEM")
	system.Flags |= uaf.FlagDISUSER

	off := uaf.DefaultRecord()
	off.Username, off.Flags = "OFF", uaf.FlagDISUSER
	f.Put(off)

	if err := f.Save(path); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer

	r, err := checkLogin(path, "SYSTEM", &out)
	if err != nil || r.Flags&uaf.FlagDISUSER == 0 || out.Len() != 0 {
		t.Errorf("a disabled SYSTEM: %v, flags %v, %q", err, r.Flags, out.String())
	}

	if _, err := checkLogin(path, "OFF", &out); err == nil || !strings.Contains(out.String(), "DISUSER") {
		t.Errorf("a disabled OFF: %v, %q", err, out.String())
	}
}
