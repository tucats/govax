package forksafe

import (
	"errors"
	"go/parser"
	"go/token"
	"io"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// listen is a wrapped listener on the loopback, closed with the test.
func listen(t *testing.T) net.Listener {
	t.Helper()

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	l = Listener(l)

	t.Cleanup(func() { _ = l.Close() })

	return l
}

// TestAccept: a wrapped listener's connections are TCP connections like
// any other: bytes go both ways, the addresses are the two ends', and
// deadlines work.
func TestAccept(t *testing.T) {
	t.Parallel()

	l := listen(t)

	type accepted struct {
		conn net.Conn
		err  error
	}

	got := make(chan accepted, 1)

	go func() {
		c, err := l.Accept()
		got <- accepted{c, err}
	}()

	client, err := net.Dial("tcp", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	a := <-got
	if a.err != nil {
		t.Fatal(a.err)
	}

	server := a.conn
	defer server.Close()

	if _, ok := server.(*net.TCPConn); !ok {
		t.Errorf("the connection is a %T, want a *net.TCPConn", server)
	}

	if server.RemoteAddr().String() != client.LocalAddr().String() || server.LocalAddr().String() != client.RemoteAddr().String() {
		t.Errorf("the server's ends %v and %v, the client's %v and %v",
			server.LocalAddr(), server.RemoteAddr(), client.LocalAddr(), client.RemoteAddr())
	}

	if _, err := client.Write([]byte("ping")); err != nil {
		t.Fatal(err)
	}

	buf := make([]byte, 4)
	if _, err := io.ReadFull(server, buf); err != nil || string(buf) != "ping" {
		t.Fatalf("the server read %q, %v", buf, err)
	}

	if _, err := server.Write([]byte("pong")); err != nil {
		t.Fatal(err)
	}

	if _, err := io.ReadFull(client, buf); err != nil || string(buf) != "pong" {
		t.Fatalf("the client read %q, %v", buf, err)
	}

	// A deadline ends a read with nothing to read.
	_ = server.SetReadDeadline(time.Now().Add(20 * time.Millisecond))

	var ne net.Error
	if _, err := server.Read(buf); !errors.As(err, &ne) || !ne.Timeout() {
		t.Errorf("a read past its deadline: %v", err)
	}
}

// TestAcceptMany: connections made faster than they are accepted are all
// accepted, none left waiting for a wake-up that doesn't come.
func TestAcceptMany(t *testing.T) {
	t.Parallel()

	l := listen(t)

	const n = 100

	var clients []net.Conn

	for range n {
		c, err := net.Dial("tcp", l.Addr().String())
		if err != nil {
			t.Fatal(err)
		}

		clients = append(clients, c)
	}

	defer func() {
		for _, c := range clients {
			_ = c.Close()
		}
	}()

	done := make(chan error, 1)

	go func() {
		for range n {
			c, err := l.Accept()
			if err != nil {
				done <- err

				return
			}

			_ = c.Close()
		}

		done <- nil
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("not every connection was accepted")
	}
}

// TestAcceptClosed: Close ends an Accept that is waiting, and every
// later one, with net.ErrClosed, as a TCPListener's does.
func TestAcceptClosed(t *testing.T) {
	t.Parallel()

	l := listen(t)

	got := make(chan error, 1)

	go func() {
		_, err := l.Accept()
		got <- err
	}()

	// Let the Accept begin to wait; if it hasn't, it is a later one.
	time.Sleep(20 * time.Millisecond)

	_ = l.Close()

	select {
	case err := <-got:
		if !errors.Is(err, net.ErrClosed) {
			t.Errorf("the waiting Accept's error: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Close didn't end the Accept")
	}

	if _, err := l.Accept(); !errors.Is(err, net.ErrClosed) {
		t.Errorf("a later Accept's error: %v", err)
	}
}

// TestNoChildInherits: while child processes are started one after
// another, each connection the server accepts and closes at once is seen
// closed by its client at once. A connection a child had inherited would
// stay open until the child ended, two seconds later (the fault the
// package prevents; on macOS, a plain listener fails this test).
func TestNoChildInherits(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no sleep to run")
	}

	sleep, err := exec.LookPath("sleep")
	if err != nil {
		t.Skip("no sleep to run")
	}

	t.Parallel()

	l := listen(t)

	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}

			_ = c.Close()
		}
	}()

	var (
		stop     atomic.Bool
		children sync.WaitGroup
		started  []*exec.Cmd
		mu       sync.Mutex
	)

	for range 4 {
		children.Go(func() {
			for !stop.Load() {
				cmd := exec.Command(sleep, "2")
				if err := cmd.Start(); err != nil {
					t.Error(err)

					return
				}

				mu.Lock()
				started = append(started, cmd)
				mu.Unlock()

				time.Sleep(2 * time.Millisecond)
			}
		})
	}

	const span = 3 * time.Second

	var (
		clients sync.WaitGroup
		made    atomic.Int64
		until   = time.Now().Add(span)
	)

	for range 8 {
		clients.Go(func() {
			for time.Now().Before(until) {
				c, err := net.Dial("tcp", l.Addr().String())
				if err != nil {
					// The host is out of ports for a moment.
					time.Sleep(10 * time.Millisecond)

					continue
				}

				start := time.Now()
				_ = c.SetReadDeadline(start.Add(10 * time.Second))

				_, err = io.ReadAll(c)
				took := time.Since(start)

				_ = c.Close()

				made.Add(1)

				if err != nil || took > time.Second {
					t.Errorf("a connection the server closed at once ended after %v: %v", took.Round(time.Millisecond), err)

					return
				}

				time.Sleep(5 * time.Millisecond)
			}
		})
	}

	clients.Wait()
	stop.Store(true)
	children.Wait()

	for _, cmd := range started {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}

	if made.Load() < 100 {
		t.Errorf("only %d connections were made in %v", made.Load(), span)
	}
}

// TestLeaf: the package imports nothing of govax.
func TestLeaf(t *testing.T) {
	t.Parallel()

	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}

	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}

		f, err := parser.ParseFile(token.NewFileSet(), e.Name(), nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}

		for _, imp := range f.Imports {
			if p, _ := strconv.Unquote(imp.Path.Value); strings.HasPrefix(p, "github.com/tucats/govax/") {
				t.Errorf("%s imports %s", e.Name(), p)
			}
		}
	}
}
