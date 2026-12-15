package main

import (
	"bytes"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tucats/govax/internal/consoledialog"
	"github.com/tucats/govax/internal/corevms"
)

// syncBuffer is a bytes.Buffer safe for a writer and a reader on two
// goroutines.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.String()
}

// dialogRig is the console's dialog (internal/consoledialog) on a host
// key line whose keys come from a pipe, with a made-up check, login, and
// session: the host line's side of the dialog (Detach, Unread, Release).
type dialogRig struct {
	t      *testing.T
	keys   *io.PipeWriter
	out    *syncBuffer
	line   *hostKeyLine
	dialog *consoledialog.Dialog

	mu       sync.Mutex
	logins   []string
	session  bytes.Buffer
	shutdown atomic.Bool
}

// newDialogRig starts the dialog, waiting, with the line its own. ALICE's
// password is SECRET; BOB has none (an open account); CAROL's login is
// refused once checked.
func newDialogRig(t *testing.T) *dialogRig {
	t.Helper()

	pr, pw := io.Pipe()
	r := &dialogRig{t: t, keys: pw, out: &syncBuffer{}}
	r.line = newHostKeyLine(pr, r.out, -1)

	d := consoledialog.New(r.line, consoledialog.Config{
		Announcement: func() string { return "WELCOME" },
		RetryLimit:   3,
		RetryTimeout: 20 * time.Second,
		Check: func(username, password string) bool {
			return username == "ALICE" && password == "SECRET" || username == "BOB" || username == "CAROL" && password == "C"
		},
		NeedsPassword: func(username string) bool { return username != "BOB" },
		Login: func(username string) error {
			r.mu.Lock()
			r.logins = append(r.logins, username)
			r.mu.Unlock()

			if username == "CAROL" {
				return &corevms.LoginRefusal{Text: "Logins are currently disabled; try again later"}
			}

			// The session takes the line's keys, as a Terminal's driver
			// does.
			r.line.SetKeys(func(p []byte) {
				r.mu.Lock()
				r.session.Write(p)
				r.mu.Unlock()
			}, nil)

			return nil
		},
		ShutDown: func() { r.shutdown.Store(true) },
	})
	r.line.released = d.Released
	r.dialog = d

	go d.Run(true)

	t.Cleanup(func() {
		_ = pw.Close()
		d.Stop()
	})

	return r
}

// typeKeys types keys at the line.
func (r *dialogRig) typeKeys(keys string) {
	r.t.Helper()

	if _, err := r.keys.Write([]byte(keys)); err != nil {
		r.t.Fatal(err)
	}
}

// await waits for cond, five seconds at most.
func (r *dialogRig) await(what string, cond func() bool) {
	r.t.Helper()

	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			r.t.Fatalf("never: %s\noutput %q", what, r.out.String())
		}

		time.Sleep(5 * time.Millisecond)
	}
}

// awaitOutput waits until the output has want after the first since
// bytes.
func (r *dialogRig) awaitOutput(since int, want string) {
	r.t.Helper()
	r.await("output "+want, func() bool { return strings.Contains(r.out.String()[since:], want) })
}

// sessionKeys is what the made-up session has been typed.
func (r *dialogRig) sessionKeys() string {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.session.String()
}

// loggedIn is the logins posted so far.
func (r *dialogRig) loggedIn() []string {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]string(nil), r.logins...)
}

const rigOpening = "\a\n\r\nWELCOME\r\n\r\n\rUsername: "

// TestConsoleDialogLogin: Return starts the dialog, a good password posts
// the login, and what was typed after the password goes to the session.
func TestConsoleDialogLogin(t *testing.T) {
	t.Parallel()

	r := newDialogRig(t)

	r.typeKeys("\r")
	r.awaitOutput(0, rigOpening)
	r.typeKeys("alice\rSECRET\rSHOW TIME\r")
	r.await("the login", func() bool { return len(r.loggedIn()) == 1 })

	if got := r.loggedIn(); got[0] != "ALICE" {
		t.Errorf("logged in %v, want ALICE", got)
	}

	r.await("the type-ahead at the session", func() bool { return r.sessionKeys() == "SHOW TIME\r" })

	if got := r.out.String(); got != rigOpening+"alice\r\n\rPassword: \r\n" {
		t.Errorf("output %q", got)
	}
}

// TestConsoleDialogRelease: the session's end gives the line back with
// its type-ahead, and the next Return starts a new dialog, after a
// carriage return when the session left the cursor mid-row (opa185's
// K01); a message at the idle console is shown on rows of its own.
func TestConsoleDialogRelease(t *testing.T) {
	t.Parallel()

	r := newDialogRig(t)

	r.typeKeys("\rBOB\r")
	r.await("BOB's login, with no password", func() bool { return len(r.loggedIn()) == 1 })

	since := len(r.out.String())
	r.line.Release(func() ([]byte, int) { return []byte("\r"), 2 })
	r.awaitOutput(since, "\a\r\n\r\nWELCOME\r\n\r\n\rUsername: ")

	r.typeKeys("\x1a")
	r.awaitOutput(since, "End of file detected\r")

	since = len(r.out.String())
	_, _ = r.dialog.Write([]byte("\nHELLO, OPERATOR\n\n"))
	r.awaitOutput(since, "\n\r\nHELLO, OPERATOR\r\n\r")
}

// TestConsoleDialogRefusal: a login the machine refuses after its
// password is told the refusal, and the dialog ends; the next Return
// starts another (opa185's I01).
func TestConsoleDialogRefusal(t *testing.T) {
	t.Parallel()

	r := newDialogRig(t)

	r.typeKeys("\rCAROL\rC\r")
	r.awaitOutput(0, "\rPassword: \r\nLogins are currently disabled; try again later\r")

	since := len(r.out.String())
	r.typeKeys("\r")
	r.awaitOutput(since, rigOpening)
}

// TestConsoleDialogFailure: a wrong password fails, and the dialog asks
// again after Return.
func TestConsoleDialogFailure(t *testing.T) {
	t.Parallel()

	r := newDialogRig(t)

	r.typeKeys("\rALICE\rWRONG\r")
	r.awaitOutput(0, "User authorization failure\r")
	r.typeKeys("\r")
	r.awaitOutput(len(rigOpening), "\r\n\rUsername: ")

	if got := r.loggedIn(); len(got) != 0 {
		t.Errorf("logged in %v after a wrong password", got)
	}
}

// TestConsoleDialogHangUp: the host terminal's input ending while the
// dialog has the line shuts the system down (D.9).
func TestConsoleDialogHangUp(t *testing.T) {
	t.Parallel()

	r := newDialogRig(t)

	_ = r.keys.Close()
	r.await("the shutdown", r.shutdown.Load)
}
