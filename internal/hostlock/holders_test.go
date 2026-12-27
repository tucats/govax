//go:build darwin || linux || freebsd || netbsd || openbsd || dragonfly || windows

package hostlock

import (
	"bufio"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// The environment variables that make this test binary a child that locks
// a file and waits (TestMain).
const (
	childFile    = "HOSTLOCK_TEST_FILE"
	childRecords = "HOSTLOCK_TEST_RECORDS"
)

func TestMain(m *testing.M) {
	if path := os.Getenv(childFile); path != "" {
		SetProcess(Process{Directory: os.Getenv(childRecords), Profile: "other", Command: "console"})

		if _, err := TryLock(path); err != nil {
			os.Stdout.WriteString(err.Error() + "\n")
			os.Exit(1)
		}

		os.Stdout.WriteString("locked\n")
		_, _ = io.Copy(io.Discard, os.Stdin) // until the test ends it

		os.Exit(0)
	}

	os.Exit(m.Run())
}

// startHolder starts a child process that holds path's lock.
func startHolder(t *testing.T, path, records string) *exec.Cmd {
	t.Helper()

	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), childFile+"="+path, childRecords+"="+records)

	if _, err := cmd.StdinPipe(); err != nil {
		t.Fatal(err)
	}

	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}

	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})

	if line, err := bufio.NewReader(out).ReadString('\n'); line != "locked\n" {
		t.Fatalf("the child said %q (%v)", line, err)
	}

	return cmd
}

func lockable(t *testing.T) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "volume.dsk")
	if err := os.WriteFile(path, []byte("blocks"), 0o600); err != nil {
		t.Fatal(err)
	}

	return path
}

func open(t *testing.T, path string) *os.File {
	t.Helper()

	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = f.Close() })

	return f
}

// TestModes holds each pair of locks to many readers or one writer.
func TestModes(t *testing.T) {
	for _, c := range []struct {
		name          string
		first, second Mode
		want          error
	}{
		{"two readers", Shared, Shared, nil},
		{"a writer beside a reader", Shared, Exclusive, ErrLocked},
		{"a reader beside a writer", Exclusive, Shared, ErrLocked},
		{"two writers", Exclusive, Exclusive, ErrLocked},
	} {
		t.Run(c.name, func(t *testing.T) {
			path := lockable(t)
			f, g := open(t, path), open(t, path)

			first, err := TryLockFile(f, path, c.first)
			if err != nil {
				t.Fatal(err)
			}

			second, err := TryLockFile(g, path, c.second)
			if !errors.Is(err, c.want) {
				t.Fatalf("the second lock: %v, want %v", err, c.want)
			}

			_ = second.Close()

			if err := first.Close(); err != nil {
				t.Fatal(err)
			}

			// The file is still the caller's, open and readable.
			if _, err := f.ReadAt(make([]byte, 6), 0); err != nil {
				t.Errorf("reading after the lock's Close: %v", err)
			}

			again, err := TryLockFile(g, path, Exclusive)
			if err != nil {
				t.Errorf("after both were let go: %v", err)
			}

			_ = again.Close()
		})
	}
}

// TestHolders: another process that holds a lock is named by its record;
// killed, its lock is gone and its record is cleared away.
func TestHolders(t *testing.T) {
	records := filepath.Join(t.TempDir(), "holders")
	path := lockable(t)

	SetProcess(Process{Directory: records, Profile: "mine", Command: "tape"})
	defer SetProcess(Process{})

	start := time.Now().Add(-time.Second)
	child := startHolder(t, path, records)

	if _, err := TryLock(path); !errors.Is(err, ErrLocked) {
		t.Fatalf("beside the child: %v, want ErrLocked", err)
	}

	// The same file by another name.
	link := filepath.Join(t.TempDir(), "link.dsk")
	if err := os.Link(path, link); err != nil {
		t.Fatal(err)
	}

	got := Holders(link)
	if len(got) != 1 {
		t.Fatalf("holders: %+v, want the child", got)
	}

	h := got[0]
	if h.PID != child.Process.Pid || h.Profile != "other" || h.Command != "console" || h.Path != path || h.Shared || h.Since.Before(start) {
		t.Errorf("holder: %+v", h)
	}

	_ = child.Process.Kill()
	_ = child.Wait()

	lock, err := TryLock(path)
	if err != nil {
		t.Fatalf("after the child was killed: %v", err)
	}

	if got := Holders(path); len(got) != 1 || got[0].PID != os.Getpid() {
		t.Errorf("holders after the child was killed: %+v, want this process", got)
	}

	_ = lock.Close()

	if left, _ := os.ReadDir(records); len(left) != 0 {
		t.Errorf("records left: %v", left)
	}
}

// TestHoldersDamaged: records that aren't ones are passed over.
func TestHoldersDamaged(t *testing.T) {
	records := t.TempDir()
	path := lockable(t)

	SetProcess(Process{Directory: records})
	defer SetProcess(Process{})

	f := open(t, path)

	id, err := fileID(f)
	if err != nil {
		t.Fatal(err)
	}

	for name, text := range map[string]string{"-1-1.json": "", "-1-2.json": "{", "-1-3.json": `{"pid":-1}`} {
		if err := os.WriteFile(filepath.Join(records, id+name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	if got := Holders(path); len(got) != 0 {
		t.Errorf("holders: %+v", got)
	}
}

// TestLongWait: a Wait that lasts is told of once, with the holder.
func TestLongWait(t *testing.T) {
	path := lockable(t)

	SetProcess(Process{Directory: t.TempDir(), Profile: "mine"})
	defer SetProcess(Process{})

	told := make(chan []Holder, 10)

	OnLongWait(func(p string, holders []Holder) {
		if p == path {
			told <- holders
		}
	})
	defer OnLongWait(nil)

	defer func(d time.Duration) { longWait = d }(longWait)
	longWait = 20 * time.Millisecond

	first, err := Wait(path)
	if err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)

	go func() {
		second, err := Wait(path)
		if err == nil {
			err = second.Close()
		}

		done <- err
	}()

	select {
	case holders := <-told:
		if len(holders) != 1 || holders[0].PID != os.Getpid() {
			t.Errorf("holders: %+v", holders)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the wait was never told of")
	}

	_ = first.Close()

	if err := <-done; err != nil {
		t.Fatal(err)
	}

	if len(told) != 0 {
		t.Error("told more than once")
	}
}
