package main

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/credential"
	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/vmserrors"
)

// LOGIN, LOGOUT, and the passwords a run asks for (docs/planning/
// PHASE-177 - connections.md, subtask 6): vms.inc's dialogs against a
// small host program that plays VMS's login, the password asked for
// before the run and typed unechoed, the refusal with no one at a
// terminal, and LOGIN and LOGOUT at govax's own console.

// playLogin plays a VAX's console with VMS's login: "sim> " and a boot,
// then a Return asks for Username: and Password: (unechoed), the
// password SECRET7 is taken and any other refused, and DCL's prompt has
// VMS's CR and NUL. LOGOUT's line goes back to waiting for a Return, and
// SHUTDOWN ends the program.
const playLogin = `printf 'sim> '
read cmd
printf 'booted\n'
while :; do
    read r || exit 0
    printf '\nUsername: '
    read user
    stty -echo; printf 'Password: '
    read pw; stty echo
    if [ "$pw" != "SECRET7" ]; then printf '\nUser authorization failure\n'; continue; fi
    printf '\n  Welcome\r\n\r\000$ '
    while read line; do
        case "$line" in
        "SHOW TIME") printf '  13-DEC-2026 12:00:00.00\r\n\r\000$ ' ;;
        LOGOUT) printf '  %s logged out at 13-DEC-2026 12:00\r\n' "$user"; break ;;
        SHUTDOWN) printf 'SHUTDOWN COMPLETE\n'; exit 0 ;;
        *) printf '%%DCL-W-IVVERB\r\n\r\000$ ' ;;
        esac
    done
done
`

// loginConnection is a connection to playLogin, %s its path: booted to
// the login's Return, and shut down from wherever the session stands,
// logged in as SYSTEM first.
const loginConnection = `! playvax.connection: the tests' VAX with VMS's login.
CONNECTION playvax
    TRANSPORT COMMAND "sh %s"
    ACCOUNT SYSTEM
    CONNECT
        WAIT "sim> " TIMEOUT 10
        TYPE "BOOT"
        WAIT "booted" TIMEOUT 10
    END CONNECT
    DISCONNECT
        LOGIN SYSTEM
        TYPE "SHUTDOWN"
        WAIT END TIMEOUT 10
    END DISCONNECT
END CONNECTION
`

// passwordAnswers gives one test a terminal to ask passwords at, with
// these answers (terminal false: no one is there).
func passwordAnswers(t *testing.T, terminal bool, answers ...string) *answerTerminal {
	t.Helper()

	at := &answerTerminal{terminal: terminal, answers: answers}

	saved := passwordTerminal
	passwordTerminal = func() credential.Terminal { return at }

	t.Cleanup(func() { passwordTerminal = saved })

	return at
}

// answerTerminal is a credential.Terminal answering from a list and
// recording its prompts.
type answerTerminal struct {
	bytes.Buffer

	terminal bool
	answers  []string
}

func (a *answerTerminal) IsTerminal() bool { return a.terminal }

func (a *answerTerminal) ReadPassword() ([]byte, error) {
	if len(a.answers) == 0 {
		return nil, io.EOF
	}

	b := []byte(a.answers[0])
	a.answers = a.answers[1:]

	return b, nil
}

// withLoginVAX is withConnectionRoot with the login-playing VAX.
func withLoginVAX(t *testing.T, script string) string {
	t.Helper()

	path := withConnectionRoot(t, script, "")

	vax := filepath.Join(rootOverride, "playlogin.sh")
	if err := os.WriteFile(vax, []byte(playLogin), 0o600); err != nil {
		t.Fatal(err)
	}

	conn := strings.Replace(loginConnection, "%s", vax, 1)
	if err := os.WriteFile(filepath.Join(rootOverride, connectionsDir, "playvax.connection"), []byte(conn), 0o600); err != nil {
		t.Fatal(err)
	}

	hostScriptOptions.connection = "playvax"

	return path
}

// TestScriptLogin_runs: the password asked for once, before the run,
// though the script's LOGIN and DISCONNECT's both log in as SYSTEM; the
// script's dialog, its LOGOUT, and DISCONNECT's LOGIN (the session being
// logged out then) each run; the password is typed and never written.
func TestScriptLogin_runs(t *testing.T) {
	path := withLoginVAX(t, "LOGIN SYSTEM\nTYPE \"SHOW TIME\"\nWAIT \"12:00:00\" TIMEOUT 10\nLOGOUT\n")
	asked := passwordAnswers(t, true, "SECRET7")

	var buf bytes.Buffer
	if err := runHostScript([]string{path}, &buf); err != nil {
		t.Fatalf("%v\n%s\n%s", err, buf.String(), readCapture(t, strings.TrimSuffix(path, ".script")+".out"))
	}

	if got := asked.String(); got != "Password for SYSTEM on playvax: \n" {
		t.Errorf("asked %q", got)
	}

	capture := readCapture(t, strings.TrimSuffix(path, ".script")+".out")

	if strings.Contains(capture, "SECRET7") {
		t.Errorf("the capture holds the password:\n%s", capture)
	}

	last := -1

	for _, note := range []string{
		"# 1 LOGIN SYSTEM\n",
		"# 1.2 LOGIN_DIALOG SYSTEM\n",
		"# 1.2.5 TYPE PASSWORD SYSTEM\n",
		"# 2 TYPE \"SHOW TIME\"\n",
		"# 4 LOGOUT\n# 4.1 LOGOUT_DIALOG\n",
		"logged out at",
		"# playvax.connection:11 LOGIN SYSTEM\n",
		"# playvax.connection:11.2.5 TYPE PASSWORD SYSTEM\n",
		"# playvax.connection:12 TYPE \"SHUTDOWN\"\n",
		"SHUTDOWN COMPLETE",
	} {
		i := strings.Index(capture, note)
		if i < last {
			t.Errorf("the capture lacks %q in its place:\n%s", note, capture)
		}

		last = i
	}
}

// TestScriptLogin_refusals: with no one at a terminal, or no answer
// (Ctrl/D), a run that logs in is refused before anything starts.
func TestScriptLogin_refusals(t *testing.T) {
	path := withLoginVAX(t, "LOGIN SYSTEM\n")

	var messages bytes.Buffer

	savedMessages := scriptMessages
	scriptMessages = &messages

	t.Cleanup(func() { scriptMessages = savedMessages })

	passwordAnswers(t, false)

	err := runHostScript([]string{path}, &bytes.Buffer{})
	if want := "%GOVAX-F-SCRIPTPWD, script " + path + " can't be run without its passwords\n" +
		"-GOVAX-I-REASON, the run logs in as SYSTEM and no one is at a terminal to give its password\n"; !vmserrors.MessageInhibited(err) || messages.String() != want {
		t.Errorf("no terminal: %v\n%s\nwant:\n%s", err, messages.String(), want)
	}

	messages.Reset()
	passwordAnswers(t, true)

	err = runHostScript([]string{path}, &bytes.Buffer{})
	if want := "%GOVAX-F-SCRIPTPWD, script " + path + " can't be run without its passwords\n" +
		"-GOVAX-I-REASON, no password given for SYSTEM: EOF\n"; !vmserrors.MessageInhibited(err) || messages.String() != want {
		t.Errorf("no answer: %v\n%s\nwant:\n%s", err, messages.String(), want)
	}
}

// TestScriptLogin_console: at govax's console, booted by --script, LOGIN
// of the console's account waits for DCL's first prompt and asks no
// password, and LOGOUT types LOGOUT and waits for govax's end.
func TestScriptLogin_console(t *testing.T) {
	path, _ := withScript(t, "LOGIN SYSTEM\nTYPE \"SHOW DEFAULT\"\nSYNC \"<NUL>$ \"\nLOGOUT\n", "")
	passwordAnswers(t, false)

	var buf bytes.Buffer
	if err := run(nil, 0, 0, &buf, nil, nil); err != nil {
		t.Fatalf("run: %v\n%s", err, buf.String())
	}

	capture := readCapture(t, strings.TrimSuffix(path, ".script")+".out")

	for _, want := range []string{
		"# 1 LOGIN SYSTEM\n# 2 TYPE \"SHOW DEFAULT\"\n",
		"# 4 LOGOUT\n# 4.1 TYPE \"LOGOUT\"\n",
		"# 4.2 WAIT END TIMEOUT 60\n",
		"ended, 0 failures\n",
	} {
		if !strings.Contains(capture, want) {
			t.Errorf("the capture lacks %q:\n%s", want, capture)
		}
	}
}

// TestScriptRequires: a REQUIRES the connection can't meet refuses the
// run before anything starts, with SCRIPTREQ and the reason.
func TestScriptRequires(t *testing.T) {
	path := withLoginVAX(t, "REQUIRES TARGET VMS\nREQUIRES LOGINS 2\nLOGIN SYSTEM\n")

	var messages bytes.Buffer

	savedMessages := scriptMessages
	scriptMessages = &messages

	t.Cleanup(func() { scriptMessages = savedMessages })

	asked := passwordAnswers(t, true, "SECRET7")

	err := runHostScript([]string{path}, &bytes.Buffer{})
	if want := "%GOVAX-F-SCRIPTREQ, script " + path + "'s requirement at line 2 can't be met\n" +
		"-GOVAX-I-REASON, the script requires 2 logins at once, and the connection playvax allows 1\n"; !vmserrors.MessageInhibited(err) || messages.String() != want {
		t.Errorf("REQUIRES LOGINS 2: %v\n%s\nwant:\n%s", err, messages.String(), want)
	}

	if asked.Len() != 0 {
		t.Errorf("a password was asked for: %q", asked.String())
	}
}

// TestScriptRun_stops: the operator's first stop ends the script's
// statements only; the second stops CLEANUP and DISCONNECT too.
func TestScriptRun_stops(t *testing.T) {
	t.Parallel()

	r := &scriptRun{}
	r.ctx, r.cancel = context.WithCancel(context.Background())
	r.abort, r.cancelAbort = context.WithCancel(context.Background())

	r.stop()

	if r.ctx.Err() == nil || r.abort.Err() != nil {
		t.Errorf("after one stop: %v, %v", r.ctx.Err(), r.abort.Err())
	}

	r.stop()

	if r.abort.Err() == nil {
		t.Error("after two stops, the abort isn't done")
	}
}

// TestScriptRun_endResets: at the run's end, the operator's terminal
// that watched the session is reset, before SCRIPTEND.
func TestScriptRun_endResets(t *testing.T) {
	t.Parallel()

	f, err := os.Create(filepath.Join(t.TempDir(), "x.out"))
	if err != nil {
		t.Fatal(err)
	}

	var watch, report bytes.Buffer

	r := &scriptRun{name: "x.script", captureFile: f, capture: bufio.NewWriter(f), watch: &watch, report: &report,
		result: make(chan *termscript.Result, 1)}
	r.ctx, r.cancel = context.WithCancel(context.Background())
	r.abort, r.cancelAbort = context.WithCancel(context.Background())
	r.result <- &termscript.Result{}

	if err := r.finish(); err != nil {
		t.Fatal(err)
	}

	if watch.String() != "\x1b>\x1b[?1l\x1b[r\x1b[m" || report.String() != "%GOVAX-I-SCRIPTEND, script x.script ended, 0 failures\n" {
		t.Errorf("watched %q, reported %q", watch.String(), report.String())
	}
}
