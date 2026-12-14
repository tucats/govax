// Package webline is a multiuser govax's web listener
// (docs/planning/PHASE-179 - web terminal plan and server.md, Decision
// 1): the HTTP server a browser connects to, which gives it govax's
// VT100 emulator (a page of plain JavaScript, embedded from static/) and
// then carries a terminal session over a WebSocket, as internal/sshline
// carries one over SSH.
//
// The package knows nothing of the machine. A Server is given (Config)
// a Dialog function, which runs the login dialog at a new line and
// returns the username it logged in (Phase 180's; a test's own), and a
// Login function, which logs the line in. cmd/govax supplies them. It is
// the only package in govax that imports net/http or crypto/tls
// (TestOnlyImporter), so the HTTP server, and the size it adds to the
// binary, stay in one place a security review can read whole.
//
// # Requests
//
// The server answers GET (and HEAD) for the page's files, "/" being
// index.html, and nothing else: no directory listings, no other method
// (405), no other path (404). GET /terminal with a WebSocket's upgrade
// headers (internal/websocket's CheckUpgrade) becomes a terminal
// session: the server takes the connection over from net/http
// ("hijacks" it), answers the handshake, and serves it on a goroutine
// of its own until the session ends.
//
// # What a browser is allowed
//
// Every reply carries headers that keep other web sites out
// (securityHeaders): a Content-Security-Policy allowing only this
// server's own files and its own WebSocket, no framing by another page
// (a page that framed the terminal could read the keys typed into it),
// no MIME sniffing, no referrer.
//
// A WebSocket isn't covered by the browser's same-origin rules: any web
// page can open one to any server, and the browser sends the page's
// origin along in the Origin header. So the upgrade is refused (403)
// unless Origin is the server's own (the scheme and host the request
// came to) or one the operator named (Config.Origins). A request with no
// Origin isn't from a browser, so no page can be behind it, and it is
// allowed: it still has to log in through the dialog. (net/http's
// CrossOriginProtection doesn't help here: it lets every GET through,
// and an upgrade is a GET.)
//
// Every request's Host must be an IP address, "localhost", or a name in
// Config.Hosts: otherwise a web page on a domain its owner points at
// 127.0.0.1 ("DNS rebinding") would be of the same origin as the server
// in the browser's eyes, and could open a terminal from the user's own
// browser.
//
// # Limits before login
//
// As sshline's: a connection that has upgraded but not logged in costs
// the server and has proved nothing, so it has Config.LoginGrace to log
// in, and only Config.MaxPending of them may wait at once, and
// Config.MaxPendingPerAddress from one address; an upgrade over either
// limit is refused (503). HTTP itself is bounded by net/http's header
// timeout and size limit.
package webline
