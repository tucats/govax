// Package sshline is a multiuser govax's SSH listener
// (docs/planning/PHASE-147 - SSH.md).
//
// On VMS a user reaches the system through a terminal line: a serial
// port, a modem, a LAT or TELNET session. govax's users reach it through
// SSH, the protocol of RFCs 4251 to 4254, which carries a terminal
// session over an encrypted connection. This package is the server side
// of that protocol, built on golang.org/x/crypto/ssh, and it is the only
// package in govax that imports it (TestOnlyImporter).
//
// The package knows nothing of the machine. A Server is given:
//
//   - a host key, which proves to each client that it reached this
//     system and not an impostor;
//   - an Authenticate function, which checks a username and password;
//   - a Login function, which logs a connected terminal in.
//
// cmd/govax supplies them. So the protocol can be tested on its own, with
// fakes, and with a whole system (internal/multitest).
//
// # A connection
//
// A client connects, and the server and client agree on keys (the
// handshake). The client then authenticates with a password. Once it is
// authenticated it opens one "session" channel, the stream a terminal
// session travels on, and makes requests on it: "pty-req" (a terminal,
// its type and size), then "shell" (start the session). At "shell" the
// server makes a Line, the connection as a terminal line, and gives it
// to Login. From then on the keys typed at the client arrive on the Line,
// and what govax's terminal driver writes to the Line goes to the client.
//
// Everything else a client can ask for is refused: a command to run
// ("exec"), a subsystem such as SFTP, environment variables, port
// forwarding, agent forwarding, X11, a second session.
//
// # Limits before login
//
// A connection that has not yet reached "shell" costs the server memory
// and, during authentication, CPU time, while it has proved nothing. So
// the server allows each one a fixed time (Config.LoginGrace) and only so
// many of them at once (Config.MaxPending), and from one address
// (Config.MaxPendingPerAddress). A connection over either limit is closed
// as soon as it is accepted.
package sshline
