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
// /PASSWORD does; "" leaves it with none.
func setPasswords(t *testing.T, s *multitest.System, passwords map[string]string) {
	t.Helper()

	if err := s.C.RTL.System.UpdateAuthorization(func(f *uaf.File) error {
		for name, pw := range passwords {
			r, ok := f.Find(name)
			if !ok {
				t.Fatalf("no account %s", name)
			}

			r.Password = ""

			if pw != "" {
				hash, err := uaf.HashPassword(pw)
				if err != nil {
					return err
				}

				r.Password = hash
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

// The refusals' messages, as VMS V7.1 showed them (testdata/mu151).
const (
	notValid  = "%SET-F-PWDNOTVAL, old password validation error; password not changed"
	badLength = "%SET-F-INVPWDLEN, password length must be between 8 and 32 characters; password not changed"
	badSyntax = "%SET-F-PWDSYNTAX, illegal password syntax; password not changed"
	notDiff   = "%SET-F-PWDNOTDIF, new password must be different from current password; password not changed"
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
