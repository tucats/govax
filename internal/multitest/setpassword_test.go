package multitest_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/uaf"
)

// SET PASSWORD (docs/planning/PHASE-151 - multiuser close-out.md, subtask
// 4): a user changes their own password at their terminal, which echoes
// none of what is typed.

// setPasswords gives each named account the password, as AUTHORIZE's
// /PASSWORD/NOPWDEXPIRED does, so that no login asks for a new one; ""
// leaves it with none.
func setPasswords(t *testing.T, s *multitest.System, passwords map[string]string) {
	t.Helper()

	if err := s.C.RTL.System.UpdateAuthorization(func(f *uaf.File) error {
		for name, pw := range passwords {
			r, ok := f.Find(name)
			if !ok {
				t.Fatalf("no account %s", name)
			}

			r.Password, r.PasswordPreExpired = "", false

			if pw != "" {
				hash, err := uaf.HashPassword(pw)
				if err != nil {
					return err
				}

				r.Password, r.PasswordChanged = hash, s.C.RTL.System.Now()
			}
		}

		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// passwordIs reports whether the account's password is now pw.
func passwordIs(t *testing.T, s *multitest.System, name, pw string) bool {
	t.Helper()

	f, err := s.C.RTL.System.Authorization()
	if err != nil {
		t.Fatal(err)
	}

	r, ok := f.Find(name)
	if !ok {
		t.Fatalf("no account %s", name)
	}

	valid, err := uaf.CheckPassword(r.Password, pw)
	if err != nil {
		t.Fatal(err)
	}

	return valid
}

// prompts is SET PASSWORD's dialogue as a terminal shows it, each prompt
// on a row of its own and nothing typed shown: the three prompts, then
// the verification again once for each of again's messages.
func prompts(again ...string) string {
	text := "$ SET PASSWORD\nOld password: \nNew password: \nVerification: \n"
	for _, msg := range again {
		text += msg + "\nVerification: \n"
	}

	return text
}

// The refusals' messages, as VMS V7.1 showed them (testdata/mu151 and
// testdata/pwd153). The accounts' minimum is DEFAULT's, 6.
const (
	notValid  = "%SET-F-PWDNOTVAL, old password validation error; password not changed"
	badLength = "%SET-F-INVPWDLEN, password length must be between 6 and 32 characters; password not changed"
	badSyntax = "%SET-F-PWDSYNTAX, illegal password syntax; password not changed"
	notDiff   = "%SET-F-PWDNOTDIF, new password must be different from current password"
	notVer    = "%SET-I-PWDNOTVER, new password verification error; please try again"
)

// unwrapped is a transcript with the rows a long line wrapped onto joined
// again: a message longer than the terminal's 80 columns continues on the
// next row, as VMS's did.
func unwrapped(text string) string {
	var b strings.Builder

	for _, row := range strings.SplitAfter(text, "\n") {
		if len(row) == 81 && strings.HasSuffix(row, "\n") {
			row = strings.TrimSuffix(row, "\n")
		}

		b.WriteString(row)
	}

	return b.String()
}

func TestSetPassword(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{alice, bob, carol}})
	setPasswords(t, s, map[string]string{"ALICE": "secret01", "CAROL": "secret03"})

	if err := s.C.RTL.System.UpdateAuthorization(func(f *uaf.File) error {
		r, _ := f.Find("CAROL")
		r.Flags |= uaf.FlagLOCKPWD

		return nil
	}); err != nil {
		t.Fatal(err)
	}

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	// Each refusal, Up at the first prompt, then a change with a
	// verification that differs first, then Up at DCL's prompt.
	a.Type(
		"SET PASSWORD", "wrongpw1", "newpass12", "newpass12",
		"SET PASSWORD", "wrongpw1", "abc", "abc",
		"SET PASSWORD", "secret01", "new-pass1", "new-pass1",
		"SET PASSWORD", "Secret 01", "secret 01", "SECRET01",
		"SET PASSWORD",
	)
	a.Press("\x1b[A")
	a.Press("\x1a")
	a.Type(
		"SET PASSWORD", " Secret 01 ", "new pass 01", "newpass02", "NEWPASS01",
		`WRITE SYS$OUTPUT "STATUS ", $STATUS`,
	)
	a.Press("\x1b[A")
	a.Type("", "LOGOUT")

	// BOB has no password: he gives an empty old one.
	b, err := s.Login("BOB")
	if err != nil {
		t.Fatal(err)
	}

	b.Type("SET PASSWORD", "", "firstpw1", "firstpw1", "LOGOUT")

	// CAROL's password is locked.
	c, err := s.Login("CAROL")
	if err != nil {
		t.Fatal(err)
	}

	c.Type("SET PASSWORD", "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	got := unwrapped(a.Transcript())

	for _, want := range []string{
		prompts() + notValid + "\n$ ",
		prompts() + badLength + "\n$ ",
		prompts() + badSyntax + "\n$ ",
		prompts() + notDiff + "\n$ ",
		"$ SET PASSWORD\nOld password: \nNew password: \n$ ",
		prompts(notVer) + "$ WRITE SYS$OUTPUT \"STATUS \", $STATUS\nSTATUS %X00030001\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("ALICE's transcript has no %q:\n%s", want, got)
		}
	}

	// Nothing typed at the prompts was shown, nor recalled by Up.
	for _, secret := range []string{"wrongpw", "newpass", "secret", "abc", "new-pass", "pass 0"} {
		if strings.Contains(strings.ToLower(got), strings.ToLower(secret)) {
			t.Errorf("ALICE's transcript shows %q:\n%s", secret, got)
		}
	}

	if !passwordIs(t, s, "ALICE", "NEWPASS01") || passwordIs(t, s, "ALICE", "secret01") {
		t.Error("ALICE's password isn't NEWPASS01")
	}

	if want := prompts() + "$ LOGOUT"; !strings.Contains(b.Transcript(), want) || !passwordIs(t, s, "BOB", "firstpw1") {
		t.Errorf("BOB's first password wasn't set:\n%s", b.Transcript())
	}

	if want := "$ SET PASSWORD\n%SET-F-PWDLOCKED, password was locked to prevent change\n"; !strings.Contains(c.Transcript(), want) {
		t.Errorf("CAROL's transcript has no %q:\n%s", want, c.Transcript())
	}

	if !passwordIs(t, s, "CAROL", "secret03") {
		t.Error("CAROL's locked password changed")
	}
}

// TestSetPasswordBatch: a batch job has no terminal, and SET PASSWORD
// reads the job's data lines, as VMS's did (testdata/mu151's P07): none,
// and it does nothing; wrong ones, and it says so; right ones, and the
// password changes.
func TestSetPasswordBatch(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: []corevms.UserAccount{alice}})

	queues := filepath.Join(t.TempDir(), "qman.json")
	s.C.QueueFile = queues
	s.C.RTL.System.SetQueueFile(queues)

	s.WriteFile("DUA1:[ALICE]PW.COM",
		"$ SET VERIFY",
		"$ SET NOON",
		"$ SET PASSWORD",
		`$ WRITE SYS$OUTPUT "NONE ", $STATUS`,
		"$ SET PASSWORD",
		"notmyold1",
		"batchpw01",
		"batchpw01",
		`$ WRITE SYS$OUTPUT "WRONG ", $STATUS`,
		"$ SET PASSWORD",
		"",
		"batchpw01",
		"batchpw01",
		`$ WRITE SYS$OUTPUT "RIGHT ", $STATUS`,
	)

	for _, cmd := range []string{
		"START/QUEUE/MANAGER",
		"INITIALIZE/QUEUE/BATCH/START PW151_Q",
		"SUBMIT/QUEUE=PW151_Q/NOPRINTER/USER=ALICE/LOG=DUA1:[ALICE]PW.LOG DUA1:[ALICE]PW.COM",
	} {
		if out := s.Dispatch(cmd); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Fatalf("%s: %s", cmd, out)
		}
	}

	if err := s.RunUntil(func() bool { return s.C.RTL.System.ExecutingJobs() == 0 }); err != nil {
		t.Fatal(err)
	}

	log := s.Dispatch("TYPE DUA1:[ALICE]PW.LOG")

	for _, want := range []string{
		"$ SET PASSWORD\n$ WRITE SYS$OUTPUT \"NONE \", $STATUS\nNONE %X00030001\n",
		"$ SET PASSWORD\nnotmyold1\nbatchpw01\nbatchpw01\n" + notValid,
		"RIGHT %X00030001",
	} {
		if !strings.Contains(unwrapped(log), want) {
			t.Errorf("the job's log has no %q:\n%s", want, log)
		}
	}

	if !passwordIs(t, s, "ALICE", "BATCHPW01") {
		t.Error("ALICE's password isn't BATCHPW01")
	}
}

// TestSetPasswordRules: the account's own rules (docs/planning/PHASE-153 -
// password expiration.md, Decision 5), as VMS 7.1 showed them
// (testdata/pwd153): ALICE's minimum of 10 (case M01); her history list
// refusing a password she chose before (K01), but not one AUTHORIZE gave
// (A07); BOB's DISPWDHIS taking one back; and SYS$PASSWORD_HISTORY_LIMIT
// keeping only CAROL's last one. A change clears the password's
// pre-expiry.
func TestSetPasswordRules(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{alice, bob, carol}})
	setPasswords(t, s, map[string]string{"ALICE": "given00001", "BOB": "bobpass01", "CAROL": "carol0001"})

	if err := s.C.RTL.System.UpdateAuthorization(func(f *uaf.File) error {
		for _, name := range []string{"ALICE", "BOB", "CAROL"} {
			r, _ := f.Find(name)
			r.PasswordLifetime, r.PasswordPreExpired = 0, true
		}

		a, _ := f.Find("ALICE")
		a.PasswordMinimum = 10

		b, _ := f.Find("BOB")
		b.Flags |= uaf.FlagDISPWDHIS

		return nil
	}); err != nil {
		t.Fatal(err)
	}

	if out := s.Dispatch("DEFINE/SYSTEM/EXECUTIVE SYS$PASSWORD_HISTORY_LIMIT 1"); out != "" {
		t.Fatal(out)
	}

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	a.Type(
		"SET PASSWORD", "given00001", "short0001", "short0001",
		"SET PASSWORD", "given00001", "alicepw0KA", "alicepw0KA",
		"SET PASSWORD", "alicepw0KA", "alicepw0KB", "alicepw0KB",
		"SET PASSWORD", "alicepw0KB", "alicepw0KB", "alicepw0KB",
		"SET PASSWORD", "alicepw0KB", "alicepw0KA", "alicepw0KA",
		`WRITE SYS$OUTPUT "STATUS ", $STATUS`,
		"SET PASSWORD", "alicepw0KB", "given00001", "given00001",
		"LOGOUT",
	)

	b, err := s.Login("BOB")
	if err != nil {
		t.Fatal(err)
	}

	b.Type(
		"SET PASSWORD", "bobpass01", "bobpass02", "bobpass02",
		"SET PASSWORD", "bobpass02", "bobpass01", "bobpass01",
		"LOGOUT",
	)

	c, err := s.Login("CAROL")
	if err != nil {
		t.Fatal(err)
	}

	c.Type(
		"SET PASSWORD", "carol0001", "carolA01", "carolA01",
		"SET PASSWORD", "carolA01", "carolB01", "carolB01",
		"SET PASSWORD", "carolB01", "carolC01", "carolC01",
		"SET PASSWORD", "carolC01", "carolB01", "carolB01",
		"SET PASSWORD", "carolC01", "carolA01", "carolA01",
		"LOGOUT",
	)

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	// PWDINHIS's line is exactly 80 columns, which unwrapped would join to
	// the next row: it is looked for in the transcript as written.
	if want := prompts() + "%SYSTEM-F-PWDINHIS, password found in history list; please choose a new password\n$ "; !strings.Contains(a.Transcript(), want) {
		t.Errorf("ALICE's transcript has no %q:\n%s", want, a.Transcript())
	}

	got := unwrapped(a.Transcript())

	for _, want := range []string{
		prompts() + "%SET-F-INVPWDLEN, password length must be between 10 and 32 characters; password not changed\n$ ",
		prompts() + notDiff + "\n$ ",
		"STATUS %X00000E74\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("ALICE's transcript has no %q:\n%s", want, got)
		}
	}

	if !passwordIs(t, s, "ALICE", "GIVEN00001") {
		t.Errorf("ALICE's password isn't GIVEN00001 again:\n%s", got)
	}

	if strings.Contains(b.Transcript(), "-F-") || !passwordIs(t, s, "BOB", "BOBPASS01") {
		t.Errorf("BOB's DISPWDHIS didn't take his old password back:\n%s", b.Transcript())
	}

	// With a limit of 1, B is remembered after C, but A isn't.
	if got := c.Transcript(); strings.Count(got, "PWDINHIS") != 1 || !passwordIs(t, s, "CAROL", "CAROLA01") {
		t.Errorf("CAROL's history wasn't held to 1:\n%s", got)
	}

	f, err := s.C.RTL.System.Authorization()
	if err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"ALICE", "BOB", "CAROL"} {
		r, _ := f.Find(name)
		if r.PasswordPreExpired {
			t.Errorf("%s is still pre-expired; a change clears it", name)
		}
	}
}

// TestSetPasswordControlY: a Ctrl/Y at one of SET PASSWORD's prompts
// ends the command with nothing changed, as the key interrupts VMS's
// image: the terminal echoes Interrupt, and DCL's prompt comes, where
// the prompt was once written again and the read went on.
func TestSetPasswordControlY(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{alice}})
	setPasswords(t, s, map[string]string{"ALICE": "secret01"})

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	// At each prompt in turn: the third after a verification that
	// differs.
	a.Type("SET PASSWORD")
	a.Press("\x19")
	a.Type(`WRITE SYS$OUTPUT "after the first"`, "SET PASSWORD", "secret01")
	a.Press("\x19")
	a.Type(`WRITE SYS$OUTPUT "after the second"`, "SET PASSWORD", "secret01", "newpass01", "newpass02")
	a.Press("\x19")
	a.Type(`WRITE SYS$OUTPUT "after the third"`, "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	got := a.Transcript()

	for _, want := range []string{
		"$ SET PASSWORD\nOld password: \n" + interrupt + "$ WRITE SYS$OUTPUT \"after the first\"\nafter the first\n",
		"Old password: \nNew password: \n" + interrupt + "$ WRITE SYS$OUTPUT \"after the second\"\nafter the second\n",
		"Verification: \n" + notVer + "\nVerification: \n" + interrupt + "$ WRITE SYS$OUTPUT \"after the third\"\nafter the third\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the transcript lacks\n%s\nin\n%s", want, got)
		}
	}

	if strings.Count(got, "Old password: ") != 3 {
		t.Errorf("a prompt was written again:\n%s", got)
	}

	if !passwordIs(t, s, "ALICE", "secret01") {
		t.Error("the password was changed")
	}
}
