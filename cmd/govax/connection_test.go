package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/gopackages/app-cli/settings"
	"github.com/tucats/govax/internal/hostpty"
	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/vmserrors"
)

// The script subcommand's connections (docs/planning/PHASE-177 -
// connections.md, subtask 5): a connection found in the root's
// connections directory, its CONNECT before the script and its
// DISCONNECT after, against a small host program that plays a VAX's
// console; the default connection; the refusals; --check and --library.

// playVAX is a shell script that plays a VAX's console: simh's "sim> ",
// a boot to "Username: ", a login, DCL's "$ " for SHOW TIME, LOGOUT back
// to "sim> ", and EXIT's "Goodbye".
const playVAX = `printf 'sim> '
read cmd
case "$cmd" in BOOT*) ;; *) echo "no boot"; exit 1 ;; esac
printf '\n\nUsername: '
read user
stty -echo; printf 'Password: '
read pw; stty echo
printf '\n\n$ '
while read line; do
    case "$line" in
    "SHOW TIME") printf '  13-DEC-2026 12:00:00.00\n$ ' ;;
    LOGOUT) printf '  %s logged out\nsim> ' "$user" ;;
    EXIT) printf 'Goodbye\n'; exit 0 ;;
    *) printf '%%DCL-W-IVVERB\n$ ' ;;
    esac
done
`

// playConnection is a connection to playVAX, %s its path.
const playConnection = `! playvax.connection: the tests' VAX.
CONNECTION playvax
    TRANSPORT COMMAND "sh %s"
    ACCOUNT SYSTEM
    FORBID KEY CTRL/E
    CONNECT
        WAIT "sim> " TIMEOUT 10
        TYPE "BOOT CPU"
        WAIT "Username: " TIMEOUT 10
        TYPE "SYSTEM"
        WAIT "Password: " TIMEOUT 10
        TYPE "MADE-UP"
        WAIT "$ " TIMEOUT 10
    END CONNECT
    DISCONNECT
        TYPE "LOGOUT"
        WAIT "sim> " TIMEOUT 10
        TYPE "EXIT"
        WAIT END TIMEOUT 10
    END DISCONNECT
END CONNECTION
`

// withConnectionRoot gives one test a root of its own with the play VAX's
// connection in its connections directory (connection, if not "", in
// place of playConnection), and the subcommand's options with the script
// text in a file. It returns the script's path.
func withConnectionRoot(t *testing.T, script, connection string) string {
	t.Helper()

	if !hostpty.Supported {
		t.Skip("no pseudo-terminals on this host")
	}

	root := t.TempDir()

	savedRoot, savedHost := rootOverride, hostRoot
	rootOverride, hostRoot = root, root

	t.Cleanup(func() { rootOverride, hostRoot = savedRoot, savedHost })

	vax := filepath.Join(root, "playvax.sh")
	if err := os.WriteFile(vax, []byte(playVAX), 0o600); err != nil {
		t.Fatal(err)
	}

	if connection == "" {
		connection = strings.Replace(playConnection, "%s", vax, 1)
	}

	if err := os.MkdirAll(filepath.Join(root, connectionsDir), 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(root, connectionsDir, "playvax.connection"), []byte(connection), 0o600); err != nil {
		t.Fatal(err)
	}

	return withHostScript(t, script, "")
}

// forgetSetting removes a setting a test set, putting back the value it
// had.
func forgetSetting(t *testing.T, key string) {
	t.Helper()

	old, had := settings.Get(key), settings.Exists(key)

	t.Cleanup(func() {
		settings.Set(key, "x")
		_ = settings.Delete(key)

		if had {
			settings.Set(key, old)
		}
	})
}

// TestScriptConnection_runs: a run by the play VAX's connection, named
// with --connection and then by vax.script.connection: CONNECT boots and
// logs in, the script runs, DISCONNECT logs out and ends the program;
// the capture notes the connection's statements with its file's name.
func TestScriptConnection_runs(t *testing.T) {
	path := withConnectionRoot(t, "TYPE \"SHOW TIME\"\nWAIT \"12:00:00\" TIMEOUT 10\nWAIT \"$ \" TIMEOUT 10\n", "")

	forgetSetting(t, scriptConnectionKey)

	for _, how := range []string{"option", "configuration"} {
		hostScriptOptions.connection = "playvax"

		if how == "configuration" {
			hostScriptOptions.connection = ""

			settings.Set(scriptConnectionKey, "playvax")
		}

		var buf bytes.Buffer
		if err := runHostScript([]string{path}, &buf); err != nil {
			t.Fatalf("%s: %v\n%s", how, err, buf.String())
		}

		if want := "%GOVAX-I-SCRIPTEND, script " + path + " ended, 0 failures\n"; buf.String() != want {
			t.Errorf("%s: the operator saw %q, want %q", how, buf.String(), want)
		}

		capture := readCapture(t, strings.TrimSuffix(path, ".script")+".out")

		last := -1

		for _, note := range []string{
			"# playvax.connection:7 WAIT \"sim> \" TIMEOUT 10\n",
			"# playvax.connection:13 WAIT \"$ \" TIMEOUT 10\n",
			"# 1 TYPE \"SHOW TIME\"\n",
			"# 3 WAIT \"$ \" TIMEOUT 10\n",
			"# playvax.connection:16 TYPE \"LOGOUT\"\n",
			"Goodbye",
			"# playvax.connection:19 WAIT END TIMEOUT 10\n",
		} {
			i := strings.Index(capture, note)
			if i < last {
				t.Errorf("%s: the capture lacks %q in its place:\n%s", how, note, capture)
			}

			last = i
		}

		// The program's output: the password typed at Password: isn't
		// echoed (the statement's note has it: TYPE PASSWORD's work).
		for _, line := range strings.Split(capture, "\n") {
			if !strings.HasPrefix(line, "#") && strings.Contains(line, "MADE-UP") {
				t.Errorf("%s: the password typed at Password: was echoed: %q", how, line)
			}
		}
	}
}

// TestScriptConnection_failures: a CONNECT that fails names the
// connection's file and line, the script doesn't run, and DISCONNECT
// does; a script typing a forbidden key is refused when loading.
func TestScriptConnection_failures(t *testing.T) {
	path := withConnectionRoot(t, "TYPE \"SHOW TIME\"\n", `CONNECTION playvax
    TRANSPORT COMMAND "printf 'nothing'; read x; echo bye"
    FORBID KEY CTRL/E
    CONNECT
        WAIT "sim> " TIMEOUT 0.5
    END CONNECT
    DISCONNECT
        TYPE "OFF"
        WAIT END TIMEOUT 10
    END DISCONNECT
END CONNECTION
`)
	hostScriptOptions.connection = "playvax"

	var buf bytes.Buffer

	err := runHostScript([]string{path}, &buf)
	if !vmserrors.MessageInhibited(err) {
		t.Fatalf("run: %v\n%s", err, buf.String())
	}

	file := filepath.Join(rootOverride, connectionsDir, "playvax.connection")

	want := "%GOVAX-E-SCRIPTFAIL, script " + file + " failed at line 5\n" +
		"-GOVAX-I-REASON, \"sim> \" not seen within 0.5 seconds\n" +
		"%GOVAX-I-SCRIPTEND, script " + path + " ended, 1 failure\n"
	if buf.String() != want {
		t.Errorf("the operator saw:\n%s\nwant:\n%s", buf.String(), want)
	}

	capture := readCapture(t, strings.TrimSuffix(path, ".script")+".out")
	if strings.Contains(capture, "SHOW TIME") || !strings.Contains(capture, "# playvax.connection:8 TYPE \"OFF\"\n") {
		t.Errorf("the capture:\n%s", capture)
	}

	// KEY CTRL/E in the script.
	if err := os.WriteFile(path, []byte("KEY CTRL/E\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	var messages bytes.Buffer

	savedMessages := scriptMessages
	scriptMessages = &messages

	t.Cleanup(func() { scriptMessages = savedMessages })

	err = runHostScript([]string{path}, &bytes.Buffer{})
	if want := "%GOVAX-F-SCRIPTSYNTAX, syntax error in script " + path + " at line 1\n" +
		"-GOVAX-I-REASON, 1 types CTRL/E, which the connection playvax forbids (FORBID KEY CTRL/E)\n"; !vmserrors.MessageInhibited(err) || messages.String() != want {
		t.Errorf("a forbidden key: %v\n%s\nwant:\n%s", err, messages.String(), want)
	}
}

// TestScriptConnection_refusals: --command with --connection, a
// connection nowhere, and one with a syntax error.
func TestScriptConnection_refusals(t *testing.T) {
	path := withConnectionRoot(t, "TYPE \"X\"\n", "CONNECTION playvax\n    TRANSPORT TELEPATHY\nEND CONNECTION\n")

	var messages bytes.Buffer

	savedMessages := scriptMessages
	scriptMessages = &messages

	t.Cleanup(func() { scriptMessages = savedMessages })

	hostScriptOptions.command, hostScriptOptions.connection = "true", "playvax"

	if err := runHostScript([]string{path}, &bytes.Buffer{}); err == nil ||
		err.Error() != "script: --command is a connection of its own, and can't be given with --connection" {
		t.Errorf("--command and --connection: %v", err)
	}

	hostScriptOptions.command = ""

	file := filepath.Join(rootOverride, connectionsDir, "playvax.connection")

	err := runHostScript([]string{path}, &bytes.Buffer{})
	if want := "%GOVAX-F-SCRIPTSYNTAX, syntax error in script " + file + " at line 2\n" +
		"-GOVAX-I-REASON, TRANSPORT is written TRANSPORT GOVAX, TRANSPORT COMMAND \"command\", or TRANSPORT BROWSER [\"url\"]\n"; !vmserrors.MessageInhibited(err) || messages.String() != want {
		t.Errorf("a syntax error: %v\n%s\nwant:\n%s", err, messages.String(), want)
	}

	messages.Reset()

	hostScriptOptions.connection = "nowhere"

	err = runHostScript([]string{path}, &bytes.Buffer{})
	if want := "govax: the connection nowhere isn't in \"" + filepath.Join(rootOverride, connectionsDir) +
		"\" or govax's library, which has govax, manual, simh, ssh-govax, telnet, web-govax\n"; !vmserrors.MessageInhibited(err) || messages.String() != want {
		t.Errorf("no such connection: %v\n%s\nwant:\n%s", err, messages.String(), want)
	}
}

// TestScriptConnection_check: --check with --connection expands CONNECT
// and DISCONNECT around the script; a .connection file is checked alone;
// --library lists the built-in connections.
func TestScriptConnection_check(t *testing.T) {
	path := withConnectionRoot(t, "TYPE \"SHOW TIME\"\n", "")

	hostScriptOptions.check, hostScriptOptions.expand, hostScriptOptions.connection = true, true, "playvax"

	var buf bytes.Buffer
	if err := runHostScript([]string{path}, &buf); err != nil {
		t.Fatal(err)
	}

	lines := strings.Split(strings.TrimSuffix(buf.String(), "\n"), "\n")
	if len(lines) != 13 || lines[0] != "playvax.connection:7   WAIT \"sim> \" TIMEOUT 10" ||
		lines[7] != "1                      TYPE \"SHOW TIME\"" ||
		lines[11] != "playvax.connection:19  WAIT END TIMEOUT 10" ||
		lines[12] != "%GOVAX-I-SCRIPTCHECKED, script "+path+" checked, 12 statements, 0 warnings" {
		t.Errorf("--check --expand --connection:\n%s", buf.String())
	}

	hostScriptOptions.expand, hostScriptOptions.connection = false, ""
	file := filepath.Join(rootOverride, connectionsDir, "playvax.connection")

	buf.Reset()

	if err := runHostScript([]string{file}, &buf); err != nil {
		t.Fatal(err)
	}

	if want := "%GOVAX-I-SCRIPTCHECKED, script " + file + " checked, 11 statements, 0 warnings\n"; buf.String() != want {
		t.Errorf("a connection file checked: %q, want %q", buf.String(), want)
	}

	hostScriptOptions.library = true

	buf.Reset()

	if err := runHostScript(nil, &buf); err != nil {
		t.Fatal(err)
	}

	// Each connection's first line, from its file, then how it reaches VMS.
	first := func(name string) string {
		text, _ := termscript.LibraryFile(name + ".connection")

		return "\n" + firstComment(text) + "\n"
	}

	for _, want := range []string{
		first("simh") + "    TRANSPORT COMMAND \"/path/to/vax /path/to/vax.ini <$EXCHANGE>\", TARGET VMS, EXCHANGE CONTAINER \"DUA1:\"\n",
		first("manual") + "    TRANSPORT COMMAND \"exec \"\"${SHELL:-/bin/sh}\"\"\", TARGET VMS, EXCHANGE CONTAINER \"DUA1:\"\n",
		first("govax") + "    TRANSPORT GOVAX, TARGET GOVAX, EXCHANGE CONTAINER \"DUA1:\"\n",
		first("telnet") + "    TRANSPORT COMMAND \"telnet vax.example.com\", TARGET VMS, EXCHANGE TYPED\n",
	} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("--library lacks %q:\n%s", want, buf.String())
		}
	}
}

// TestScriptConnection_govax: a connection by TRANSPORT GOVAX boots govax
// in the process, as --script does, the script at its console, IF TARGET
// GOVAX true.
func TestScriptConnection_govax(t *testing.T) {
	path, _ := withScript(t, "IF TARGET GOVAX\n    SYNC \"$ \" TIMEOUT 60\n    TYPE \"LOGOUT\"\nEND IF\nWAIT END\n", "")

	saved := hostScriptOptions
	hostScriptOptions.command, hostScriptOptions.output, hostScriptOptions.connection = "", "", "govax"
	hostScriptOptions.check = false

	t.Cleanup(func() { hostScriptOptions = saved })

	var buf bytes.Buffer
	if err := runHostScript([]string{path}, &buf); err != nil {
		t.Fatalf("%v\n%s", err, buf.String())
	}

	if want := "%GOVAX-I-SCRIPTEND, script " + path + " ended, 0 failures\n"; buf.String() != want {
		t.Errorf("the operator saw %q, want %q", buf.String(), want)
	}

	capture := readCapture(t, strings.TrimSuffix(path, ".script")+".out")
	if !strings.Contains(capture, "# 3 TYPE \"LOGOUT\"\n") {
		t.Errorf("the capture:\n%s", capture)
	}
}
