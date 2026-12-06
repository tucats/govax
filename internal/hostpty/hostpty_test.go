//go:build darwin || linux

package hostpty

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// output is what a program on a pseudo-terminal has written, read on a
// goroutine of its own.
type output struct {
	mu   sync.Mutex
	text strings.Builder
	done chan struct{}
}

// reading reads p's master until it ends.
func reading(p *PTY) *output {
	o := &output{done: make(chan struct{})}

	go func() {
		defer close(o.done)

		buf := make([]byte, 4096)

		for {
			n, err := p.Master.Read(buf)

			o.mu.Lock()
			o.text.Write(buf[:n])
			o.mu.Unlock()

			if err != nil {
				return
			}
		}
	}()

	return o
}

func (o *output) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()

	return o.text.String()
}

// expect waits, 10 seconds at most, for want in what has been written.
func (o *output) expect(t *testing.T, want string) {
	t.Helper()

	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); {
		if strings.Contains(o.String(), want) {
			return
		}

		time.Sleep(10 * time.Millisecond)
	}

	t.Fatalf("never written: %q; there is %q", want, o.String())
}

func TestStart(t *testing.T) {
	t.Parallel()

	p, err := Start(exec.Command("/bin/sh", "-c", `test -t 0 && echo tty; stty size; read x; echo "got $x"; read y; stty size`), 100, 30)
	if err != nil {
		t.Fatal(err)
	}

	defer p.Close()

	o := reading(p)

	o.expect(t, "tty")
	o.expect(t, "30 100")

	// The terminal's line discipline turns a Return into a newline.
	if _, err := p.Master.WriteString("abc\r"); err != nil {
		t.Fatal(err)
	}

	o.expect(t, "got abc")

	if err := p.SetSize(132, 40); err != nil {
		t.Fatal(err)
	}

	if _, err := p.Master.WriteString("\r"); err != nil {
		t.Fatal(err)
	}

	o.expect(t, "40 132")

	if err := p.Wait(); err != nil {
		t.Errorf("the program's end: %v", err)
	}
}

func TestHangUp(t *testing.T) {
	t.Parallel()

	// The shell ignores SIGHUP, and its child doesn't: the group is
	// signalled, and a program that ignores SIGHUP is killed after grace.
	p, err := Start(exec.Command("/bin/sh", "-c", `trap "" HUP; echo ready; sleep 30; echo late`), 80, 24)
	if err != nil {
		t.Fatal(err)
	}

	defer p.Close()

	o := reading(p)
	o.expect(t, "ready")

	done := make(chan struct{})
	ended := make(chan error, 1)

	go func() {
		ended <- p.Wait()
		close(done)
	}()

	start := time.Now()

	p.HangUp(200*time.Millisecond, done)

	select {
	case err := <-ended:
		if err == nil {
			t.Error("the program ended normally")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the program wasn't ended")
	}

	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("the hang-up took %v", took)
	}

	if strings.Contains(o.String(), "late") {
		t.Errorf("the program went on: %q", o.String())
	}
}

// TestVi is the spike (Decision 10): vi, a full-screen editor, run on a
// pseudo-terminal, edits a file by keys typed at the master.
func TestVi(t *testing.T) {
	t.Parallel()

	vi, err := exec.LookPath("vi")
	if err != nil {
		t.Skip("no vi on this host")
	}

	path := filepath.Join(t.TempDir(), "spike.txt")

	if err := os.WriteFile(path, []byte("first\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(vi, path)
	cmd.Env = append(os.Environ(), "TERM=vt100", "HOME="+t.TempDir(), "EXINIT=", "VIMINIT=set nocp")

	p, err := Start(cmd, 80, 24)
	if err != nil {
		t.Fatal(err)
	}

	defer p.Close()

	o := reading(p)
	o.expect(t, "first")

	// Append a line, and write and quit.
	for _, keys := range []string{"o", "second line", "\x1b", ":wq\r"} {
		if _, err := p.Master.WriteString(keys); err != nil {
			t.Fatal(err)
		}

		time.Sleep(50 * time.Millisecond)
	}

	ended := make(chan error, 1)

	go func() { ended <- p.Wait() }()

	select {
	case err := <-ended:
		if err != nil {
			t.Errorf("vi's end: %v", err)
		}
	case <-time.After(10 * time.Second):
		p.HangUp(0, nil)
		t.Fatalf("vi didn't end:\n%q", o.String())
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if string(got) != "first\nsecond line\n" {
		t.Errorf("the file: %q", got)
	}
}
