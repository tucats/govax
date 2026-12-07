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

// dialogue is SET PASSWORD's prompts as a terminal shows them, each on a
// row of its own and nothing typed shown, for the prompts given.
func dialogue(prompts ...string) string {
	return "$ SET PASSWORD\n" + strings.Join(prompts, "\n") + "\n"
}

var (
	allThree = dialogue("Old password: ", "New password: ", "Verification: ")
	oldOnly  = dialogue("Old password: ")
)

func TestSetPassword(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{alice, bob, carol}})
	setPasswords(t, s, map[string]string{"ALICE": "secret1", "CAROL": "secret3"})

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

	// Each refusal, then a change, then Up at the next prompt.
	a.Type(
		"SET PASSWORD", "wrongpw",
		"SET PASSWORD", "secret1", "newpass1", "newpass2",
		"SET PASSWORD", "secret1", "abc", "abc",
		"SET PASSWORD", "secret1", "new-pass", "new-pass",
		"SET PASSWORD", "secret1", "Secret 1", "SECRET1",
		"SET PASSWORD", " Secret 1 ", "new pass 1", "NEWPASS1",
		`WRITE SYS$OUTPUT "STATUS ", $STATUS`,
	)
	a.Press("\x1b[A")
	a.Type("", "LOGOUT")

	// BOB has no password: he gives an empty old one.
	b, err := s.Login("BOB")
	if err != nil {
		t.Fatal(err)
	}

	b.Type("SET PASSWORD", "", "firstpw", "firstpw", "LOGOUT")

	// CAROL's password is locked.
	c, err := s.Login("CAROL")
	if err != nil {
		t.Fatal(err)
	}

	c.Type("SET PASSWORD", "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	got := a.Transcript()

	for _, want := range []string{
		oldOnly + "%SET-E-PWDNOTVAL, old password validation error - password unchanged\n$ ",
		allThree + "%SET-E-PWDNOTVER, new password verification error - password unchanged\n$ ",
		allThree + "%SYSTEM-F-INVPWDLEN, password length must be between 6 and 32 characters\n$ ",
		allThree + "%SET-E-PWDSYNTAX, illegal password syntax\n$ ",
		allThree + "%SYSTEM-F-PWDNOTDIF, new password must be different from current password\n$ ",
		allThree + "$ WRITE SYS$OUTPUT \"STATUS \", $STATUS\nSTATUS %X00030001\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("ALICE's transcript has no %q:\n%s", want, got)
		}
	}

	// Nothing typed at the prompts was shown, nor recalled by Up.
	for _, secret := range []string{"wrongpw", "newpass", "secret", "abc", "new-pass", "Secret", "new pass 1", "pass 1"} {
		if strings.Contains(strings.ToLower(got), strings.ToLower(secret)) {
			t.Errorf("ALICE's transcript shows %q:\n%s", secret, got)
		}
	}

	if !passwordIs(t, s, "ALICE", "NEWPASS1") || passwordIs(t, s, "ALICE", "secret1") {
		t.Error("ALICE's password isn't NEWPASS1")
	}

	if want := allThree + "$ LOGOUT"; !strings.Contains(b.Transcript(), want) || !passwordIs(t, s, "BOB", "firstpw") {
		t.Errorf("BOB's first password wasn't set:\n%s", b.Transcript())
	}

	if want := "$ SET PASSWORD\n%SET-E-PWDLOCKED, password was locked to prevent change\n"; !strings.Contains(c.Transcript(), want) {
		t.Errorf("CAROL's transcript has no %q:\n%s", want, c.Transcript())
	}

	if !passwordIs(t, s, "CAROL", "secret3") {
		t.Error("CAROL's locked password changed")
	}
}

// TestSetPasswordBatch: a batch job has no terminal to type the passwords
// at.
func TestSetPasswordBatch(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: []corevms.UserAccount{alice}})

	queues := filepath.Join(t.TempDir(), "qman.json")
	s.C.QueueFile = queues
	s.C.RTL.System.SetQueueFile(queues)

	s.WriteFile("DUA1:[ALICE]PW.COM", "$ SET PASSWORD", `$ WRITE SYS$OUTPUT "AFTER ", $STATUS`)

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

	if want := "%SET-F-NOTTERM, input device is not a terminal\n"; !strings.Contains(log, want) {
		t.Errorf("the job's log has no %q:\n%s", want, log)
	}
}
