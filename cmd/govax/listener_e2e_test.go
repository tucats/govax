//go:build darwin || linux

package main

import (
	"bufio"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"
)

// freePort is a TCP port on the loopback that nothing listens at now.
func freePort(t *testing.T) int {
	t.Helper()

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	port := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()

	return port
}

// TestMultiuserListens is govax --multiuser --ssh 127.0.0.1:port at a terminal
// (docs/planning/PHASE-147 - SSH.md, Decisions 3 and 8): it makes a host
// key in the (test's) home, says where it listens and the key's
// fingerprint, answers a connection as an SSH server, and stops
// listening when it shuts down.
func TestMultiuserListens(t *testing.T) {
	t.Parallel()

	port := freePort(t)
	address := "127.0.0.1:" + strconv.Itoa(port)

	g := startPTYCommand(t, logoutShutsDown(t, asGovax(t, "--multiuser", "--ssh", address)))

	g.expect("%GOVAX-I-HOSTKEYMADE, a new SSH host key was made in ")
	g.expect("ssh_host_ed25519_key")
	g.expect("%GOVAX-I-LISTENING, listening for SSH logins at " + address)
	g.expect("-GOVAX-I-HOSTKEY, host key SHA256:")
	g.expect(noRemoteWarning) // a new authorization file's accounts have no passwords
	g.expect("$ ")

	conn, err := net.DialTimeout("tcp", address, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}

	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))

	hello, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil || !strings.HasPrefix(hello, "SSH-2.0-govax") {
		t.Errorf("the server's identification: %q, %v", hello, err)
	}

	g.typeLine("LOGOUT")
	g.expect("Shut down? (Y or N) [N]: ")
	g.typeLine("Y")

	if status := g.exitStatus(); status != 0 {
		t.Errorf("exit status %d:\n%s", status, g.text())
	}

	// The connection that never logged in was closed.
	if _, err := conn.Read(make([]byte, 1)); err == nil {
		t.Error("the pending connection is still open")
	}

	conn.Close()

	if c, err := net.DialTimeout("tcp", address, time.Second); err == nil {
		c.Close()
		t.Error("govax still listens after its shutdown")
	}
}
