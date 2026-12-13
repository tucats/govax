package termscript

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/hostpty"
)

// startHost starts a /bin/sh script on a pseudo-terminal, or skips the
// test on a host with none.
func startHost(t *testing.T, script string) *HostTerminal {
	t.Helper()

	if !hostpty.Supported {
		t.Skip("no pseudo-terminals on this host")
	}

	term, err := StartHost(exec.Command("/bin/sh", "-c", script), 80, 24)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		term.HangUp()
		_ = term.Close()
	})

	return term
}

// TestHostTerminal scripts a host program on a pseudo-terminal: a prompt
// waited for, a line typed (the pseudo-terminal echoes it, in its
// ordinary mode), the answer on the screen's second row, WAIT INPUT
// refused at once, WAIT QUIET, and the program's end.
func TestHostTerminal(t *testing.T) {
	t.Parallel()

	term := startHost(t, `printf 'name? '; read x; echo "hello $x"; read y; echo "bye"`)

	r := runScript(t, term, Options{}, `SET FAILURE CONTINUE
WAIT "name? " TIMEOUT 10
TYPE "VAX"
WAIT "hello VAX" TIMEOUT 10
EXPECT SCREEN "name? VAX" ROW 1
EXPECT SCREEN "hello VAX" ROW 2
WAIT INPUT TIMEOUT 10
WAIT QUIET 0.2 TIMEOUT 10
TYPE "x"
WAIT "bye" TIMEOUT 10
WAIT END TIMEOUT 10
`)

	wantFailures(t, r, Failure{Line: 7, Reason: "this terminal can't tell when the session waits for input: wait for text, or use WAIT QUIET"})

	if r.Stopped || !term.Ended() {
		t.Errorf("stopped %v, ended %v", r.Stopped, term.Ended())
	}

	if err := term.Close(); err != nil {
		t.Errorf("the program's end: %v", err)
	}
}

// TestHostTerminalHangUp: HANGUP ends a program that would read for
// ever, by SIGHUP to its process group.
func TestHostTerminalHangUp(t *testing.T) {
	t.Parallel()

	term := startHost(t, `echo ready; while read x; do echo "got $x"; done`)

	r := runScript(t, term, Options{}, `WAIT "ready" TIMEOUT 10
TYPE "one"
WAIT "got one" TIMEOUT 10
HANGUP
WAIT END TIMEOUT 10
`)

	if !r.OK() {
		t.Fatalf("%v\n%s", r.Failures, r.Capture)
	}

	if err := term.Close(); err == nil || !strings.Contains(err.Error(), "signal") {
		t.Errorf("the program's end: %v, want a signal", err)
	}
}

// TestHostTerminalSize: SET SIZE sets the pseudo-terminal's window, which
// the program reads (stty size: rows, then columns).
func TestHostTerminalSize(t *testing.T) {
	t.Parallel()

	term := startHost(t, `echo ready; read x; stty size; read y; stty size`)

	r := runScript(t, term, Options{}, `WAIT "ready" TIMEOUT 10
SET SIZE 132 50
TYPE "a"
WAIT "50 132" TIMEOUT 10
SET SIZE 100 30
TYPE "b"
WAIT "30 100" TIMEOUT 10
WAIT END TIMEOUT 10
`)

	if !r.OK() {
		t.Fatalf("%v\n%s", r.Failures, r.Capture)
	}
}

// TestHostSync: on a host program, which can't say when it waits for
// input, SYNC waits for its text and SYNC QUIET for quiet; TYPE FILE
// types a file's lines, nothing waited for between them.
func TestHostSync(t *testing.T) {
	t.Parallel()

	term := startHost(t, `printf '$ '; while read x; do [ "$x" = END ] && break; echo "got $x"; printf '$ '; done; echo done`)

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "lines.txt"), []byte("alpha\nbeta\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	sc, err := ParseWith(filepath.Join(dir, "probe.script"), `SYNC "$ " TIMEOUT 10
TYPE FILE "lines.txt"
SYNC QUIET 0.3 TIMEOUT 10
TYPE "END"
SYNC "done" TIMEOUT 10
WAIT END TIMEOUT 10
`, LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}

	r := sc.Run(NewSession(term, Options{}))
	if !r.OK() {
		t.Fatalf("%v\n%s", r.Failures, r.Capture)
	}

	for _, want := range []string{"got alpha", "got beta"} {
		if !strings.Contains(string(r.Output), want) {
			t.Errorf("no %q in the output:\n%s", want, r.Capture)
		}
	}
}
