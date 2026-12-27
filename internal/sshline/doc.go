// Package sshline is the SSH listener of a multiuser govax. It accepts
// connections from SSH clients and presents each one to the system as a VMS
// terminal line.
//
// On a real VAX, a user reached VMS through a terminal line: a serial port, a
// modem, or a network terminal session. A govax user can connect with an SSH
// client instead:
//
//	ssh -p 2222 smith@host
//
// SSH (RFCs 4251 to 4254) carries a terminal session over an encrypted
// connection. This package is the server side. It uses golang.org/x/crypto/ssh
// for the protocol, and no other package of govax may import that module
// (TestOnlyImporter).
//
// cmd/govax starts a [Server] for the --ssh option of --multiuser. The Server
// knows nothing of the machine. Its [Config] supplies what it needs:
//
//   - HostKey is the private key that proves to a client that it has reached
//     this system and not an impostor. [LoadHostKey] reads the key from its
//     file, and creates the file the first time.
//   - Checker checks each username and password. It is a breakin.Checker,
//     which every listener of the system shares, so that failures on one count
//     on all (internal/breakin). A server without a Checker creates its own
//     from the Authenticate function.
//   - Login starts a VMS session on a connected line.
//
// The protocol can therefore be tested with substitutes for all three.
//
// # The life of a connection
//
// A connection passes through these steps:
//
//  1. The client and the server agree on encryption keys, and the client
//     verifies the host key.
//  2. The server sends its banner, which is the text of SYS$ANNOUNCE, the VMS
//     logical name that holds the announcement.
//  3. The client authenticates with a password, by either the "password" or
//     the "keyboard-interactive" method. Public keys are not supported. The
//     reply to every failure is the same, and does not reveal whether the
//     account exists.
//  4. The client opens a "session" channel, the stream that a terminal
//     session travels on. It sends the request "pty-req" with the type and
//     size of its terminal, and then "shell".
//  5. At "shell", the server creates a [Line] and passes it to Config.Login.
//     From then on, the keys that the client sends arrive on the Line, and the
//     output of the VMS terminal driver goes to the client.
//  6. At logout, the system hangs up the Line, and the client receives exit
//     status 0. If Login refuses the session, the client receives the reason
//     and exit status 1.
//
// The server refuses everything else that a client can request. That
// includes a command to run ("exec"), SFTP, environment variables, a second
// session, and the forwarding of ports, agents, and X11. A new request type
// is a security decision, not only a case in the session method.
//
// # Limits before login
//
// A connection costs the server memory and CPU time before it has proved
// anything. The server therefore limits connections that have not reached
// "shell":
//
//   - Config.LoginGrace limits the time that each one may take.
//   - Config.MaxPending limits their total number, and
//     Config.MaxPendingPerAddress the number from one address. An IPv6
//     address counts as its /64 network. A connection over either limit is
//     closed as soon as it is accepted.
//   - Config.MaxAuthTries limits the passwords that one connection may try.
//
// After login, a keep-alive request detects a client that has disappeared
// without closing its connection.
//
// # Lines
//
// A Line implements the KeyLine interface of internal/corevms, a terminal
// line that passes its keys to the terminal driver as they arrive. The driver
// provides the echo and the line editing, as for any other terminal.
//
// Three goroutines use a Line. One reads the channel and delivers the keys,
// one writes the output of the driver, and the machine itself hangs up the
// Line and asks for its size. Two rules follow:
//
//   - A field that they share is protected by the mutex of the Line or is
//     atomic.
//   - [Line.HangUp] must never wait for the client, because the machine calls
//     it. A client that has stopped reading would otherwise stop the whole
//     system (TestSlowReader).
//
// A client that requested no terminal is usually a script, for example
// commands piped into ssh. Its lines end with a line feed, which the Line
// converts to the carriage return that the terminal driver expects. The end of
// its input is not a hang-up, because output may still be on its way.
//
// The EDIT command can run an editor of the host, such as vi.
// [Line.RunHostProgram] in relay.go runs it on a pseudo-terminal
// (internal/hostpty) and passes keys and output between the two until it
// ends.
//
// # Files
//
//   - server.go: the listener, the limits, authentication, and the requests
//     of a session.
//   - line.go: the Line.
//   - relay.go: a host program that runs at a Line.
//   - hostkey.go: the host key, an Ed25519 key in a file that only its owner
//     may read. A key file that other users can read is refused.
//
// # Testing and further reading
//
// server_test.go tests the protocol with substitutes, and
// TestNoInsecureAlgorithms checks the algorithms that are offered. Other
// tests log in to a whole system with internal/multitest. TestMix184 is the
// largest: the console, SSH, and two browsers use one system at once.
// docs/SECURITY.md describes the threats, and the design is in
// docs/planning/PHASE-147 - SSH.md.
package sshline
