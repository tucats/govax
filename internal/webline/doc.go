// Package webline is the web listener of a multiuser govax. It lets a user log
// in from a web browser. It is an HTTP server that sends the browser a VT100
// terminal emulator, written in JavaScript, and then carries a terminal
// session to that emulator over a WebSocket. internal/sshline is the
// equivalent for SSH.
//
// cmd/govax starts a [Server] for the --web option of --multiuser. The Server
// knows nothing of the machine. Its [Config] supplies what it needs: the
// Checker that checks each password (internal/breakin, shared with every
// other listener), the announcement, and a Login function that starts a VMS
// session on a connected line.
//
// webline is the only package of govax that may import net/http or crypto/tls
// (TestOnlyImporter). A security review can therefore find the whole HTTP
// server in one place.
//
// # Parts of the package
//
// The Go files are the server:
//
//   - server.go: the listener, the checks on each request, the limits, and
//     the course of a session.
//   - pagefile.go: the files of the page as they are sent, compressed and
//     with their entity tags.
//   - dialog.go: the login dialog at a new connection.
//   - line.go: a WebSocket as a VMS terminal line.
//   - certificate.go, reload.go, and redirect.go: HTTPS.
//   - problem.go: refusals that suggest a mistake in the configuration.
//   - embed_files.go and embed_zip.go: the files of the page, embedded as they
//     are or compressed, depending on the build (internal/embedzip).
//
// The directory static holds the page, and static/vt100 holds the emulator.
// jstest holds the tests of the JavaScript, with a README.md that introduces
// the language for a reader new to it. Everything in static is served to
// browsers, so nothing else may be put there.
//
// # Requests
//
// The server answers GET and HEAD for the files of the page, with "/" as
// index.html. Any other path returns 404 and any other method 405. GET
// /terminal with the headers of a WebSocket upgrade starts a terminal session.
// The server then takes the TCP connection over from net/http ("hijacks" it),
// completes the handshake (internal/websocket), and serves the connection on a
// goroutine of its own.
//
// A file of text (the page, its scripts, and its style) is sent compressed
// with gzip to a browser whose Accept-Encoding header accepts that, which
// makes the page about a third of its size on the network. Each file also has
// an entity tag (ETag). The files are sent with "Cache-Control: no-cache", so
// a browser that kept them asks each time whether they changed, and names the
// tag (If-None-Match). The answer is 304, with no content, unless this govax
// has a different file. pagefile.go prepares both forms of every file once,
// for the life of the process.
//
// Nothing else is compressed: no refusal, and never the WebSocket, where
// passwords travel. The length of a compressed reply can reveal a secret in it
// if an attacker chose some of its text (the attacks named CRIME and BREACH),
// and the files of the page have neither a secret nor anything of the request
// in them (TestCompressionHoldsNoSecret).
//
// # Protection against other web sites
//
// The user of a terminal has a browser that also visits other sites. A page of
// such a site must not be able to use the terminal. Several checks prevent
// that:
//
//   - Origin. A browser lets any page open a WebSocket to any server, and only
//     sends the origin of the page (its scheme and host) in the Origin header.
//     The server refuses an upgrade (403) unless the origin is its own or is
//     in Config.Origins. A request without the header does not come from a
//     page in a browser. It is allowed, and must still log in.
//   - Host. The host name of each request must be an IP address, "localhost",
//     or a name in Config.Hosts. This prevents DNS rebinding, in which the
//     owner of a hostile domain points its name at 127.0.0.1. The browser
//     would then treat the hostile page and this server as the same origin.
//   - Headers of each reply (securityHeaders). The Content-Security-Policy
//     lets the page load only files of this server and connect only to its
//     WebSocket. It also forbids a script or a style inside the HTML. Other
//     headers prevent another page from framing the terminal, where it could
//     capture keys, and prevent a browser from guessing the type of a file.
//
// # HTTPS
//
// With Config.Certificate, the server uses HTTPS. It accepts TLS 1.2 and later,
// and only HTTP/1.1, which the WebSocket upgrade requires. [LoadCertificate]
// loads the certificate of the operator, or creates and keeps a self-signed
// one. cmd/govax always supplies a certificate if the server listens on
// anything but the loopback address.
//
// The server also does the following:
//
//   - It loads a renewed certificate while it runs. It looks at the files at
//     most once per Config.CertificateInterval (reload.go).
//   - It redirects plain HTTP that arrives at the HTTPS port (redirect.go). A
//     user who types an address without https:// causes this.
//   - It sends Strict-Transport-Security for a host name, but not for an IP
//     address or localhost, where the header would affect other servers on
//     the computer of the user.
//
// # Proxies
//
// If a proxy forwards the connections, they all come from the address of the
// proxy. The limits and the break-in detection would then treat every user as
// one. Proxies report the real address of the client in the header
// X-Forwarded-For, and the scheme in X-Forwarded-Proto. Anyone can send those
// headers, so the server believes them only from the addresses in
// Config.Proxies. The client is the last address in X-Forwarded-For that is
// not itself a proxy.
//
// # Limits before login
//
// A connection that has not logged in has proved nothing. As in sshline, the
// configuration limits how long it may last before the dialog starts
// (LoginGrace), how many may exist (MaxPending), and how many may come from one
// address (MaxPendingPerAddress). An IPv6 address counts as its /64 network.
// An upgrade over a limit is refused with 503.
//
// # Limits on connections
//
// Those limits count terminals. Every other connection is one that has asked
// for nothing yet, or for a file of the page, and each holds a file descriptor
// of the process that every session shares. The server counts them from the
// accept (connlimit.go): Config.MaxConnections in all, and
// Config.MaxConnectionsPerAddress from one address. It closes a connection
// over a limit at once, with no reply. A connection gives its place back when
// it closes or becomes a terminal. Time limits end the connections that only
// wait: 10 seconds for the headers of a request, 60 seconds between requests,
// and Config.WriteTimeout for a reply. The connections of a proxy in
// Config.Proxies pass the limit by address, because they are its clients'.
//
// # The life of a session
//
//  1. The page opens the WebSocket and sends the size of its screen.
//  2. The login dialog runs (internal/logindialog). It waits for a Return,
//     prompts as VMS does, and passes each attempt to Config.Checker. Each
//     prompt has a time limit, and the whole dialog may last five minutes.
//  3. Config.Login starts the session. Keys that were typed during the last
//     check are given to it as type-ahead.
//  4. The VMS terminal driver reads the keys and writes the output. The server
//     pings the browser at intervals, and ends a session whose browser no
//     longer answers.
//
// The messages on the WebSocket are:
//
//	binary, page to server   keys, as the bytes that a VT100 sends
//	binary, server to page   output, as the bytes that a VT100 receives
//	text, page to server     {"size":[columns,rows]} or {"type":"vt100"}
//	text, server to page     {"state":"loggedout"}, {"state":"refused"},
//	                         or {"state":"shutdown"}
//
// A session ends in one of these ways. The numbers are WebSocket close codes:
//
//   - LOGOUT: "loggedout" is sent, then 1000.
//   - A login that is refused, or a dialog that ends without one: the text
//     that explains it, "refused", and 1008.
//   - A shutdown of the system: "shutdown", then 1001. [Server.Close] ends the
//     connections that have not logged in. The others end when the system
//     hangs up their lines.
//   - A lost browser: the line hangs up, and the processes of the user are
//     deleted, as with a dropped SSH connection.
//
// The page displays the end in its status bar, and a Return there connects
// again.
//
// # The line
//
// A [Line] implements the KeyLine interface of internal/corevms, as the Line
// of sshline does. Its VMS device is on the controller TTW: TTW0:, TTW1:, and
// so on. The size that the page sends sets the width and page length of the
// device, up to the VMS limits of 511 columns and 255 rows.
//
// [Line.HangUp] must never wait for the browser, because the machine calls it
// (TestSlowReader).
//
// # The emulator
//
// static/vt100 is a VT100 in JavaScript, written from the DEC VT100 User Guide:
// parser.js, terminal.js, screen.js, charsets.js, reports.js, keys.js, and
// picture.js. It uses nothing of a web page, so that node can run its tests.
//
// It is the second VT100 of govax. internal/vtscreen is the first, in Go, for
// tests. TestVT100CrossCheck sends the same bytes to both and compares them
// after each step. The bytes come from every recording in testdata and from
// random streams. A change to one emulator must be made in the other.
//
// # The page
//
// index.html loads main.js, which connects the other modules of static:
//
//	render.js      draws the screen: a div for each line, and a span for each
//	               run of one rendition. It rebuilds a line only if it changed.
//	scrollback.js  the lines that scrolled off the top, in memory only. A
//	               LOGOUT clears them.
//	scrollbar.js   the scroll bar beside the screen
//	keyboard.js    converts a key event to the name of a VT100 key
//	keypad.js      the keypad on the screen, with the names of the EDT
//	               functions while a program uses the keypad
//	paste.js       sends a paste as typed keys, in small pieces, and
//	               prepares the text of a copy
//	status.js      the status bar and the settings panel
//	settings.js    the settings, kept in the localStorage of the browser
//	bell.js        the bell: a flash, a beep, or nothing
//	connection.js  the WebSocket and its states
//	bytelog.js     a record of the bytes in each direction, for tests
//	terminal.css   the style of the page
//
// main.js also defines window.govaxTerminal, the object through which tests
// read the screen and the state of the page (internal/browsertest).
//
// # Maintenance rules
//
//   - The JavaScript is served exactly as it is written, compressed only on
//     its way to the browser. Do not add npm, a build step, or a library from
//     elsewhere.
//   - Compress only the files of the page. A reply that holds anything of the
//     request or of a session must be sent as it is, and internal/websocket
//     must agree to no compression (see Requests, above).
//   - Keep scripts and styles out of index.html. The Content-Security-Policy
//     stops them from running (TestPageFiles).
//   - Keep the files of the emulator in ASCII (TestVT100CoreASCII).
//   - A change to the keys in keyboard.js needs the same change in the table
//     of internal/browsertest/keys.go.
//   - The functions Event, Problem, and CertificateReloaded of Config are
//     called on the goroutines of connections. They must be safe for that.
//   - A new kind of request, header, or option is a change to the security of
//     the server. Read docs/SECURITY.md first, and add a test to
//     security_test.go.
//
// # Testing
//
//   - "go test" runs the JavaScript tests (TestVT100Core) if node 22 or later
//     is installed. GOVAX_NODE can name it.
//   - browser_test.go uses the page in a real browser, and is skipped if there
//     is none. Run "go run ./tools/look" to see the page itself.
//   - system_test.go logs in to a whole system. TestWeb180Oracle and
//     TestWeb180bOracle replay logins that were recorded on a real VMS system
//     (testdata/web180 and testdata/web180b).
//   - security_test.go, pagefiles_test.go, and unprivileged_test.go hold the
//     tests of the security reviews.
//
// # Further reading
//
// The designs are in docs/planning: PHASE-179 - web terminal plan and
// server.md, PHASE-180 - web login dialog.md, PHASE-181 - web emulator
// core.md, and PHASE-183 - web terminal in the browser.md.
package webline
