package sshline

import (
	"bytes"
	"net"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// A client that stops reading (docs/planning/PHASE-184 - web terminal
// milestone.md, subtask 9; Phase 180's follow-up): the session's output
// waits on the client, for the SSH channel's window or for TCP's
// buffers, but govax's hang-up of the line doesn't, nor does the
// session's writing once the line has hung up. HangUp is called on the
// machine's goroutine (a logout, STOP, the shutdown), so a hang-up
// waiting on the client would stop the whole system.

// stallingConn is a connection whose reads stop when stall is called,
// as a client's that no longer reads its socket: what the server sends
// fills the network's buffers. Close ends a stalled read.
type stallingConn struct {
	net.Conn

	once    sync.Once
	stalled chan struct{}
	closed  chan struct{}
	mu      sync.Mutex
	stall   bool
}

func newStallingConn(c net.Conn) *stallingConn {
	return &stallingConn{Conn: c, stalled: make(chan struct{}), closed: make(chan struct{})}
}

func (c *stallingConn) Read(p []byte) (int, error) {
	c.mu.Lock()
	stall := c.stall
	c.mu.Unlock()

	if stall {
		<-c.closed

		return 0, net.ErrClosed
	}

	return c.Conn.Read(p)
}

func (c *stallingConn) Close() error {
	c.once.Do(func() { close(c.closed) })

	return c.Conn.Close()
}

// stop makes the reads stall from now on.
func (c *stallingConn) stop() {
	c.mu.Lock()
	c.stall = true
	c.mu.Unlock()
}

// TestSlowReader: a session writing to a client that has stopped
// reading, first its channel (the SSH window runs out), then its socket
// too (TCP's buffers fill), with the default keep-alive, which would see
// the client gone only after 90 seconds: the line's HangUp returns at
// once, and the session's writes end when the connection closes,
// closeGrace later.
func TestSlowReader(t *testing.T) {
	t.Parallel()

	for _, socket := range []bool{false, true} {
		name := "channel"
		if socket {
			name = "socket"
		}

		t.Run(name, func(t *testing.T) {
			t.Parallel()

			ts := startServer(t, Config{}, "")

			tcp, err := net.Dial("tcp", ts.addr())
			if err != nil {
				t.Fatal(err)
			}

			conn := newStallingConn(tcp)
			t.Cleanup(func() { _ = conn.Close() })

			c, chans, reqs, err := ssh.NewClientConn(conn, ts.addr(), &ssh.ClientConfig{
				User: "alice", Auth: []ssh.AuthMethod{ssh.Password("secret")},
				HostKeyCallback: ssh.InsecureIgnoreHostKey(), //nolint:gosec // a test's own server
				Timeout:         5 * time.Second,
			})
			if err != nil {
				t.Fatal(err)
			}

			client := ssh.NewClient(c, chans, reqs)

			sess, err := client.NewSession()
			if err != nil {
				t.Fatal(err)
			}

			// The session's output is never read: the channel's window
			// runs out once the client's buffer is full.
			if _, err := sess.StdoutPipe(); err != nil {
				t.Fatal(err)
			}

			if err := sess.RequestPty("vt100", 24, 80, ssh.TerminalModes{}); err != nil {
				t.Fatal(err)
			}

			if err := sess.Shell(); err != nil {
				t.Fatal(err)
			}

			var line *Line

			waitFor(t, "the login", func() bool {
				ts.mu.Lock()
				defer ts.mu.Unlock()

				if len(ts.lines) > 0 {
					line = ts.lines[0]
				}

				return line != nil
			})

			if socket {
				conn.stop()
			}

			// The session writes until the line is gone.
			wrote := make(chan int, 1)

			go func() {
				chunk := bytes.Repeat([]byte("output "), 1<<13)
				total := 0

				for !line.HungUp() && total < 1<<30 {
					n, _ := line.Write(chunk)
					total += n
				}

				wrote <- total
			}()

			// Once the writes are stuck, the system hangs the line up.
			time.Sleep(500 * time.Millisecond)

			done := make(chan struct{})

			go func() {
				line.HangUp()
				close(done)
			}()

			select {
			case <-done:
			case <-time.After(time.Second):
				t.Fatal("HangUp waited on a client not reading")
			}

			select {
			case <-wrote:
			case <-time.After(closeGrace + 5*time.Second):
				t.Fatal("the session's writes waited on a client not reading after the hang-up")
			}
		})
	}
}
