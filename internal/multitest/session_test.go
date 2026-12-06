package multitest_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/tucats/gopackages/app-cli/settings"
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/dclcmd"
	"github.com/tucats/govax/internal/dclshell"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// TestSessionStart is an interactive login's DCL's start: the welcome,
// govax's own line; no last-login line at a first login, and at the
// next the line VMS writes, its day padded with a space; the home made
// SYS$LOGIN and the default directory; Ctrl/Y on and Ctrl/T off; the
// login procedure run, whose SET PROMPT is the session's prompt alone.
func TestSessionStart(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	dclcmd.BuildVersion = "1.1-9999"

	s := multitest.New(t, multitest.Options{Homes: true, Accounts: []corevms.UserAccount{alice}})

	s.WriteFile("DUA1:[ALICE]LOGIN.COM",
		`$ WRITE SYS$OUTPUT "LOGIN.COM RAN"`,
		`$ SET PROMPT="ALICE> "`)

	first, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	first.Type(
		`WRITE SYS$OUTPUT F$ENVIRONMENT("DEFAULT")`,
		`WRITE SYS$OUTPUT F$TRNLNM("SYS$LOGIN")`,
		`WRITE SYS$OUTPUT F$ENVIRONMENT("CONTROL")`,
		"LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, first.Transcript())
	}

	want := "\tWelcome to GOVAX 1.1-9999 Emulating OpenVMS 7.1\n" +
		"LOGIN.COM RAN\n" +
		"ALICE> WRITE SYS$OUTPUT F$ENVIRONMENT(\"DEFAULT\")\n" +
		"DUA1:[ALICE]\n" +
		"ALICE> WRITE SYS$OUTPUT F$TRNLNM(\"SYS$LOGIN\")\n" +
		"DUA1:[ALICE]\n" +
		"ALICE> WRITE SYS$OUTPUT F$ENVIRONMENT(\"CONTROL\")\n" +
		"Y\n" +
		"ALICE> LOGOUT\n"

	if got := first.Transcript(); !strings.HasPrefix(got, want) {
		t.Errorf("the first session:\n%s\nwant it to begin\n%s", got, want)
	}

	if p := settings.Get(dclshell.PromptSetting); p != "" {
		t.Errorf("the session's SET PROMPT set %s to %q", dclshell.PromptSetting, p)
	}

	// /PERMANENT would change the configuration, which needs SYSPRV, as
	// it does at the console: ALICE hasn't it.
	perm, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	perm.Type(`SET PROMPT="P> "/PERMANENT`, "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, perm.Transcript())
	}

	if got := perm.Transcript(); !strings.Contains(got, "%SYSTEM-F-NOPRIV") || strings.Contains(got, "\nP> ") {
		t.Errorf("ALICE's SET PROMPT/PERMANENT:\n%s", got)
	}

	if p := settings.Get(dclshell.PromptSetting); p != "" {
		t.Errorf("a refused SET PROMPT/PERMANENT set %s to %q", dclshell.PromptSetting, p)
	}

	// The next login is told of the first.
	next, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	next.Type("LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, next.Transcript())
	}

	last := regexp.MustCompile(`(?m)^    Last interactive login on [A-Z][a-z]+day, ([ 123]\d)-[A-Z]{3}-\d{4} \d\d:\d\d$`)

	m := last.FindStringSubmatch(next.Transcript())
	if m == nil {
		t.Fatalf("the second session has no last-login line:\n%s", next.Transcript())
	}

	if m[1][0] == '0' {
		t.Errorf("the day is padded with a zero: %q", m[0])
	}
}

// TestWelcomeLogical is the welcome from SYS$WELCOME: its text, or with
// "@", a file's lines.
func TestWelcomeLogical(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Homes: true, Accounts: []corevms.UserAccount{alice}})

	s.Dispatch(`DEFINE/SYSTEM SYS$WELCOME "Hello from the welcome"`)

	l, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	l.Type("LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatal(err)
	}

	if got := l.Transcript(); !strings.HasPrefix(got, "Hello from the welcome\n$ LOGOUT\n") {
		t.Errorf("transcript:\n%s", got)
	}

	s.WriteFile("DUA1:[000000]WELCOME.TXT", "Line one", "Line two")
	s.Dispatch(`DEFINE/SYSTEM SYS$WELCOME "@DUA1:[000000]WELCOME.TXT"`)

	l, err = s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	l.Type("LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatal(err)
	}

	if got := l.Transcript(); !strings.HasPrefix(got, "Line one\nLine two\n    Last interactive login on ") {
		t.Errorf("transcript:\n%s", got)
	}
}
