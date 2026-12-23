// Package webline is a multiuser govax's web listener
// (docs/planning/PHASE-179 - web terminal plan and server.md, Decision
// 1): the HTTP server a browser connects to, which gives it govax's
// VT100 emulator (a page of plain JavaScript, embedded from static/) and
// then carries a terminal session over a WebSocket, as internal/sshline
// carries one over SSH.
//
// The package knows nothing of the machine. A Server is given (Config)
// a break-in Checker (internal/breakin), which checks each username and
// password its login dialog is given, the announcement and the dialog's
// timers, and a Login function, which logs the line in. cmd/govax
// supplies them. It is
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
// # HTTPS
//
// With Config.Certificate (LoadCertificate: the operator's, or one
// govax makes and keeps), the server speaks HTTPS: TLS 1.2 or later, and
// HTTP/1.1 only, since a WebSocket's upgrade is HTTP/1.1's. Each reply
// then carries Strict-Transport-Security for a host name (not an IP
// address, nor localhost, where it would bind every other server on the
// user's computer), and the policy names wss: rather than ws:. With no
// certificate, plain HTTP: cmd/govax gives one to a server off the
// loopback. A certificate renewed in its files, or govax's own near its
// end, is taken up as the server runs (reload.go). Plain HTTP at an
// HTTPS server, a browser given an address
// with no scheme, is answered with a redirect to https:// at the same
// host, port, and path (redirect.go).
//
// # Behind a proxy
//
// A proxy in front of the server (one that speaks HTTPS to browsers, or
// serves several sites at one address) connects from its own address, so
// every browser would seem to be one client, at the proxy's address, to
// the pending limits and to break-in detection. Proxies say whom they
// forward for in X-Forwarded-For, a list each proxy adds the address it
// heard from to, and how the browser reached them in X-Forwarded-Proto.
// Anyone can send those headers, so the server believes them only from
// the proxies the operator names (Config.Proxies): from one of those, the
// client is X-Forwarded-For's last address that isn't a proxy's, and the
// scheme is X-Forwarded-Proto's last. A proxy may give the server its own
// Host, not the one the browser used; the browser's origin is then named
// in Config.Origins.
//
// # Limits before login
//
// As sshline's: a connection that has upgraded but not logged in costs
// the server and has proved nothing, so it has Config.LoginGrace to log
// in, and only Config.MaxPending of them may wait at once, and
// Config.MaxPendingPerAddress from one address; an upgrade over either
// limit is refused (503). HTTP itself is bounded by net/http's header
// timeout and size limit.
//
// # Refusals and events
//
// Config.Event is told of what happens to a terminal connection: its
// start, its login or the refusal of one, and its end. The refusals that
// usually mean the configuration needs fixing (an unknown Host, an
// origin not allowed, a failed TLS handshake, the limits above) are
// Problems (problem.go), told to Config.Problem, or as Event lines with
// none. net/http's own log is read for the failed handshakes alone.
//
// # The line
//
// Each WebSocket is a Line, a terminal line as corevms sees one (a
// KeyLine, which pushes its keys to the terminal driver as they come).
// Its unit is on a controller of its own, TTW (Line.Controller): TTW0:,
// TTW1:, ..., numbered as SSH's TTA0: to TTV7: are, from one pool of
// logins that vax.multiuser.maxusers limits.
//
// What the page and the server send each other:
//
//	binary message, page to server   keys typed, as a VT100 sends them
//	binary message, server to page   what the session writes, a VT100's bytes
//	text message, page to server     control: {"size":[columns,rows]},
//	                                 {"type":"vt100"}
//	text message, server to page     the session's state: {"state":"loggedout"},
//	                                 {"state":"refused"}, or {"state":"shutdown"}
//
// A size is clamped to VMS's largest terminal, 511 columns by 255 rows,
// and the unit's width and page follow it (what SHOW TERMINAL and
// F$GETDVI report).
//
// A session goes like this (Server.session): the page opens the
// WebSocket and sends its size; the login dialog runs (dialog.go:
// internal/logindialog's, VMS's, fed the keys with Line.ReadKeys, each
// try checked by Config.Checker), and gives back the keys typed during
// the last check (Line.UnreadKeys), which go to DCL as type-ahead, as
// VMS keeps what is typed ahead of a login; Config.Login logs the line
// in. From then on the driver reads the keys. Every KeepAliveInterval
// the server pings the browser, and a browser that misses KeepAliveMax
// pings in a row is gone.
//
// The dialog: Return (or Ctrl/C, Ctrl/Y, Ctrl/Z) starts it, and until
// one comes the connection has only LoginGrace, after which it is closed
// with nothing written; once begun, each prompt has Config.RetryTimeout
// (LGI_RETRY_TMO), and the whole at most maxDialog. A dialog that ends
// without a login (Config.RetryLimit failures, LGI_RETRY_LIM; a
// timeout; Ctrl/Z) hangs the line up, as VMS hangs up a remote line
// (docs/planning/PHASE-180 - web login dialog.md, Decisions 2 and 7).
// A test may give Config.Dialog, which runs in its place.
//
// How a session ends, and the WebSocket close code (RFC 6455, 7.4.1) the
// page sees:
//
//   - LOGOUT: "loggedout", then 1000.
//   - A refused login (Config.Login's error, its text written to the
//     screen; or the dialog's end, its own text written): "refused", then
//     1008.
//   - The browser gone (the tab closed, the network lost, the pings
//     unanswered): the line hangs up, and the user's processes are deleted,
//     as a dropped SSH connection's are.
//   - The server's Close (a shutdown's first step): each connection not
//     yet logged in is told "shutdown", then 1001, the server going away;
//     those logged in end with the system's shutdown, which hangs their
//     lines up after Close, telling each page the same.
//
// The page shows each end in its status bar, and Return there opens a
// new connection, whose dialog that Return begins.
//
// # The page's VT100
//
// The page's terminal is JavaScript of govax's own, in static/vt100/
// (docs/planning/PHASE-181 - web emulator core.md): a VT100 with the
// advanced video option, written from DEC's VT100 User Guide as
// internal/vtscreen is, touching no web page so node can test it. Its
// tests are jstest/*.test.js, which TestVT100Core runs where node 22 or
// later is installed (GOVAX_NODE, or node on PATH), and
// TestVT100CrossCheck holds it to vtscreen over every capture in
// testdata, testdata/vt181's streams, and random ones.
// jstest/README.md says how it is built and tested.
//
// # The page
//
// The page (docs/planning/PHASE-182 - web browser under test.md, its
// first one, and PHASE-183 - web terminal in the browser.md, the whole)
// is static/index.html and its modules, each a part of the page:
//
//	main.js      ties them together: the core, its screen drawn at the
//	             window's size in character cells of the font (sent as
//	             the size message when the socket opens and when the
//	             area's size settles), keys and text in, the test hook
//	render.js    the screen as a div per line, a span per run of one
//	             rendition, a line rebuilt only when it changes; the
//	             line sizes (DECDWL, DECDHL) and reverse screen as classes;
//	             the view, kept lines above the screen's when scrolled back
//	scrollback.js the lines scrolled off the whole screen's top
//	             (Screen.scrolledOff), as many as the settings keep, in
//	             the page's memory only; the view's place among them; the
//	             scroll bar's and the wheel's arithmetic
//	scrollbar.js the page's own scroll bar at the screen's right, shown
//	             while the settings keep lines: a thumb to drag, the
//	             track pressed for a screenful
//	keyboard.js  a key event to a VT100 key's name (the keypad by its
//	             code, Ctrl with a key, a printing key's character),
//	             which the core turns into bytes in its modes
//	keypad.js    the on-screen keypad, arrows, and control keys, with
//	             EDT's functions shown while the keypad is in
//	             application mode
//	paste.js     a paste as the bytes typed, sent paced; a copy's text
//	status.js    the status bar (state, LEDs, size, how far back the view
//	             is) and the settings panel
//	settings.js  the settings kept in the browser's localStorage
//	bell.js      the bell: a flash, a beep, or nothing
//	bytelog.js   the test hook's record of the bytes each way, bounded
//	connection.js the WebSocket and its states
//
// The page holds no script or style of its own, which the Content
// Security Policy wouldn't run. window.govaxTerminal is its test hook
// (the screen's picture, its size, the connection's state, the bytes
// each way, the settings, the bell, the keypad, the scrollback).
// browser_test.go drives
// the page in a real browser through internal/browsertest, before a
// fake host and before a whole system, skipped where there is no
// browser; the modules that touch no page are tested by node too
// (jstest).
package webline
