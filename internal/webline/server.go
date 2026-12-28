package webline

import (
	"bufio"
	"crypto/tls"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tucats/govax/internal/breakin"
	"github.com/tucats/govax/internal/forksafe"
	"github.com/tucats/govax/internal/websocket"
)

// Files is the page's files, under "static/": index.html and what it
// loads. Which build embeds them, and how, is embed_files.go's and
// embed_zip.go's (internal/embedzip).
var Files fs.FS = files

// The limits before login (doc.go), by default: sshline's
// (docs/planning/PHASE-147 - SSH.md, Decision 2).
const (
	DefaultLoginGrace           = 60 * time.Second
	DefaultMaxPending           = 10
	DefaultMaxPendingPerAddress = 3

	// DefaultKeepAliveInterval and DefaultKeepAliveMax are how often a
	// logged-in browser is pinged, and how many intervals may pass
	// unanswered before its connection is taken to be lost (sshline's).
	DefaultKeepAliveInterval = 30 * time.Second
	DefaultKeepAliveMax      = 3
)

// The HTTP server's own limits: how long a request's headers may take,
// how long a connection may wait between requests, and how large its
// headers may be (govax's choices).
const (
	readHeaderTimeout = 10 * time.Second
	idleTimeout       = 60 * time.Second
	maxHeaderBytes    = 16 << 10
)

// maxMessage is the largest WebSocket message a browser may send: keys
// and control messages are small, and a paste is sent in pieces.
const maxMessage = 64 << 10

// terminalPath is the path of the WebSocket a terminal session uses.
const terminalPath = "/terminal"

// Config is what a Server is given.
type Config struct {
	// Checker checks each username and password the login dialog is
	// given (dialog.go), counting failures toward break-in evasion with
	// every other listener's. With none, nothing logs in.
	Checker *breakin.Checker

	// Announcement, if not nil, is SYS$ANNOUNCE's text, shown when a
	// dialog starts ("" for none).
	Announcement func() string

	// RetryLimit and RetryTimeout are the dialog's LGI_RETRY_LIM and
	// LGI_RETRY_TMO; 0 for each one's default (logindialog's).
	RetryLimit   int
	RetryTimeout time.Duration

	// Dialog, if not nil, runs in place of the login dialog: it reads the
	// keys with the line's ReadKeys, writes to it, and returns the
	// username it authenticated, or an error to hang the line up (having
	// written what the user should see). A test's. It runs on the
	// connection's goroutine, within LoginGrace.
	Dialog func(line *Line) (username string, err error)

	// Clock, if not nil, is the login dialog's clock in place of the
	// host's: a test's, which moves the time by hand, so that a prompt
	// times out when the test means it to and never because the host was
	// slow.
	Clock Clock

	// Connected, if not nil, is told of each terminal connection's line as
	// its connection begins, before the dialog: a test harness's (the
	// lines a page's connections make, logged in or not). It runs on the
	// connection's goroutine.
	Connected func(line *Line)

	// Login logs in the terminal session on line, once the dialog has
	// given its username: it returns once the session's process exists,
	// or with the refusal, whose text the browser is sent before the
	// line hangs up. Needed with a Checker or a Dialog.
	Login func(line *Line) error

	// KeepAliveInterval and KeepAliveMax are the keep-alive's
	// (keepAlive); 0 for each one's default.
	KeepAliveInterval time.Duration
	KeepAliveMax      int

	// Event, if not nil, is told of what happens, a line of text each. It
	// is called on connections' goroutines, and must be safe for that.
	Event func(text string)

	// Problem, if not nil, is told of the requests refused for reasons
	// that usually mean the configuration needs fixing (problem.go), in
	// place of Event. It is called on connections' goroutines, and must
	// be safe for that.
	Problem func(p Problem)

	// Hosts are the host names, besides IP addresses and "localhost",
	// that a request's Host may name (doc.go).
	Hosts []string

	// Origins are the origins ("https://vax.example.com"), besides the
	// server's own, from which a page may open a terminal (doc.go).
	Origins []string

	// Certificate, if not nil, makes the server speak HTTPS
	// (LoadCertificate); with none, plain HTTP. A change in its files
	// is taken up as the server runs (reload.go).
	Certificate *Certificate

	// CertificateInterval is how often, at most, the server looks at its
	// certificate's files for a change (reload.go); 0 for
	// DefaultCertificateInterval.
	CertificateInterval time.Duration

	// CertificateReloaded, if not nil, is told of each certificate the
	// server takes up from its files once it is running (the certificate,
	// nil), and of each change in them that it couldn't take up (nil,
	// the error). It is called on a connection's goroutine, and must be
	// safe for that.
	CertificateReloaded func(c *Certificate, err error)

	// MaxConnections and MaxConnectionsPerAddress limit the connections
	// that aren't a terminal's, in all and from one address, and
	// WriteTimeout is how long a reply may take to write
	// (connlimit.go). Zero is the default of each.
	MaxConnections           int
	MaxConnectionsPerAddress int
	WriteTimeout             time.Duration

	// Proxies are the addresses (and ranges) of the proxies in front of
	// the server whose X-Forwarded-For and X-Forwarded-Proto headers are
	// believed (doc.go's "Behind a proxy"). A request from anywhere else
	// has its own address, whatever its headers say.
	Proxies []netip.Prefix

	// The limits before login (doc.go); 0 for each one's default.
	LoginGrace           time.Duration
	MaxPending           int
	MaxPendingPerAddress int
}

// Clock is the time as the login dialog sees it (Config.Clock).
type Clock interface {
	// Now is the time.
	Now() time.Time

	// After returns a channel that receives the time once d has passed.
	After(d time.Duration) <-chan time.Time
}

// hostClock is the host's clock, the dialog's when Config.Clock is nil.
type hostClock struct{}

func (hostClock) Now() time.Time                         { return time.Now() }
func (hostClock) After(d time.Duration) <-chan time.Time { return time.After(d) }

// clock is the login dialog's clock.
func (s *Server) clock() Clock {
	if s.cfg.Clock != nil {
		return s.cfg.Clock
	}

	return hostClock{}
}

// Server is a web listener (doc.go).
type Server struct {
	cfg  Config
	http *http.Server

	// pages are the page's files, ready to send, by the names requests
	// use (pagefile.go).
	pages map[string]*pageFile

	mu       sync.Mutex
	listener net.Listener
	closed   bool

	// cert is the certificate the server presents, which a change in its
	// files replaces; watch is the state of its looks at them
	// (reload.go).
	cert  atomic.Pointer[Certificate]
	watch certificateWatch

	// down is set by Close, for the lines (Line.shutdown): a session that
	// ends after it ends with the system's shutdown.
	down atomic.Bool

	// pending are the upgraded connections not yet logged in, and the
	// address of each; perAddress counts them by address; pendingLines
	// their Lines, once the upgrade has made them.
	pending      map[net.Conn]string
	perAddress   map[string]int
	pendingLines map[net.Conn]*Line

	// conns counts the connections that aren't a terminal's, and
	// connsPerAddress counts them by address; connProblemAt is when one
	// refused at a limit was last told (connlimit.go).
	conns           int
	connsPerAddress map[string]int
	connProblemAt   time.Time

	// wg counts the upgraded connections still being served, which
	// net/http no longer tracks once it has handed them over. A
	// connection is counted by admit, under mu, so that none is added
	// once Close has begun (Wait may then be waiting).
	wg sync.WaitGroup
}

// New returns a Server with cfg.
func New(cfg Config) (*Server, error) {
	if (cfg.Dialog != nil || cfg.Checker != nil) && cfg.Login == nil {
		return nil, errors.New("webline: a login dialog with no Login function")
	}

	cfg.KeepAliveInterval = orDefault(cfg.KeepAliveInterval, DefaultKeepAliveInterval)
	cfg.KeepAliveMax = orDefault(cfg.KeepAliveMax, DefaultKeepAliveMax)
	cfg.LoginGrace = orDefault(cfg.LoginGrace, DefaultLoginGrace)
	cfg.MaxPending = orDefault(cfg.MaxPending, DefaultMaxPending)
	cfg.MaxPendingPerAddress = orDefault(cfg.MaxPendingPerAddress, DefaultMaxPendingPerAddress)
	cfg.CertificateInterval = orDefault(cfg.CertificateInterval, DefaultCertificateInterval)
	cfg.MaxConnections = orDefault(cfg.MaxConnections, DefaultMaxConnections)
	cfg.MaxConnectionsPerAddress = orDefault(cfg.MaxConnectionsPerAddress, DefaultMaxConnectionsPerAddress)
	cfg.WriteTimeout = orDefault(cfg.WriteTimeout, DefaultWriteTimeout)

	pages, err := pageFiles()
	if err != nil {
		return nil, err
	}

	s := &Server{
		cfg: cfg, pages: pages,
		pending: map[net.Conn]string{}, perAddress: map[string]int{}, pendingLines: map[net.Conn]*Line{},
		connsPerAddress: map[string]int{},
	}

	s.http = &http.Server{
		Handler:           s,
		ReadHeaderTimeout: readHeaderTimeout,
		IdleTimeout:       idleTimeout,
		MaxHeaderBytes:    maxHeaderBytes,

		// A reply to a client that reads it too slowly is given up. A
		// terminal's connection is taken over from net/http and has
		// deadlines of its own (upgrade).
		WriteTimeout: cfg.WriteTimeout,

		// net/http would log a client's broken requests to standard
		// error, which is the operator's terminal: they are not the
		// operator's business. A failed TLS handshake is a Problem
		// (errorLog).
	}
	s.http.ErrorLog = log.New(&errorLog{s: s}, "", 0)

	if cfg.Certificate != nil {
		s.cert.Store(cfg.Certificate)
		s.watch.seen = cfg.Certificate.stamp
	}

	return s, nil
}

func orDefault[T int | time.Duration](v, def T) T {
	if v <= 0 {
		return def
	}

	return v
}

func (s *Server) event(format string, args ...any) {
	if s.cfg.Event != nil {
		s.cfg.Event(fmt.Sprintf(format, args...))
	}
}

// Serve accepts connections on l until Close, and returns nil then; any
// other error ends it too. A Serve called after Close (the goroutine that
// calls it started late) closes l at once and returns nil, as a Serve
// that Close ended does.
func (s *Server) Serve(l net.Listener) error {
	// No host program started as a connection is accepted may inherit it
	// (internal/forksafe).
	l = forksafe.Listener(l)

	// The connections are counted from here, and one past a limit is
	// closed (connlimit.go).
	l = &limitListener{Listener: l, s: s}

	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		_ = l.Close()

		return nil
	}

	s.listener = l
	s.mu.Unlock()

	var err error

	if s.cfg.Certificate != nil {
		// The certificate is presented through GetCertificate, which
		// takes up a change in its files (reload.go).
		//
		// HTTP/1.1 only: a WebSocket's upgrade is HTTP/1.1's, and a
		// browser that had agreed on HTTP/2 for the page would have to
		// open another connection for it anyway.
		s.http.TLSConfig = &tls.Config{
			GetCertificate: s.getCertificate,
			MinVersion:     tls.VersionTLS12,
			NextProtos:     []string{"http/1.1"},
		}
		s.http.TLSNextProto = map[string]func(*http.Server, *tls.Conn, http.Handler){}

		// What ServeTLS does, but each connection over a sniffConn,
		// which answers plain HTTP with a redirect (redirect.go).
		err = s.http.Serve(&redirectListener{Listener: l, s: s, config: s.http.TLSConfig})
	} else {
		err = s.http.Serve(l)
	}

	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}

	return err
}

// Addr is the address the server listens at, or nil before Serve.
func (s *Server) Addr() net.Addr {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.listener == nil {
		return nil
	}

	return s.listener.Addr()
}

// Close stops the listener, ends every request in progress, and ends
// every terminal connection not yet logged in (a shutdown's first step):
// a page in its login dialog is told "shutdown" and given close code
// 1001, the server going away. Sessions logged in are not touched: their
// lines close as their processes end (Wait waits for them), telling their
// pages the same (Line.HangUp).
func (s *Server) Close() error {
	s.down.Store(true)

	s.mu.Lock()
	s.closed = true

	var lines []*Line

	for conn := range s.pending {
		if line, ok := s.pendingLines[conn]; ok {
			lines = append(lines, line)
		} else {
			// Its upgrade isn't finished (upgradeLine): the browser may
			// have its answer already, so the connection isn't cut off
			// here. serveLine tells the line of the shutdown once there
			// is one; until then this limits how long a browser that
			// won't take the answer can hold the upgrade's write.
			_ = conn.SetDeadline(time.Now().Add(closeGrace))
		}
	}
	s.mu.Unlock()

	for _, line := range lines {
		line.goingAway()
	}

	return s.http.Close()
}

// Wait waits until every terminal connection the server accepted has
// ended: after Close, and once the sessions logged in have been ended.
func (s *Server) Wait() { s.wg.Wait() }

// admit counts conn among the pending connections and the connections
// served (wg: the caller calls s.wg.Done when it has ended), or reports
// false when that would pass a limit, or the server is closed. An IPv6
// client is counted by its /64 network (docs/SECURITY.md, finding S1-8).
func (s *Server) admit(conn net.Conn, address string) bool {
	address = breakin.SourceAddress(address)

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed || len(s.pending) >= s.cfg.MaxPending || s.perAddress[address] >= s.cfg.MaxPendingPerAddress {
		return false
	}

	s.pending[conn] = address
	s.perAddress[address]++
	s.wg.Add(1)

	return true
}

// full reports whether a connection from address would pass a pending
// limit now, so that an upgrade can be refused before it is made.
func (s *Server) full(address string) bool {
	address = breakin.SourceAddress(address)

	s.mu.Lock()
	defer s.mu.Unlock()

	return s.closed || len(s.pending) >= s.cfg.MaxPending || s.perAddress[address] >= s.cfg.MaxPendingPerAddress
}

// release takes conn out of the pending connections (it has logged in,
// or is gone), once.
func (s *Server) release(conn net.Conn) {
	s.mu.Lock()
	defer s.mu.Unlock()

	address, ok := s.pending[conn]
	if !ok {
		return
	}

	delete(s.pending, conn)
	delete(s.pendingLines, conn)

	if s.perAddress[address]--; s.perAddress[address] <= 0 {
		delete(s.perAddress, address)
	}
}

// ServeHTTP answers one request (doc.go's "Requests").
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.securityHeaders(w.Header(), r)

	if !s.knownHost(r.Host) {
		s.problem(Problem{Kind: ProblemHost, Address: s.clientAddress(r), Detail: r.Host})
		http.Error(w, "unknown host", http.StatusForbidden)

		return
	}

	if r.URL.Path == terminalPath {
		s.upgrade(w, r)

		return
	}

	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)

		return
	}

	s.serveFile(w, r)
}

// securityHeaders sets the headers every reply carries (doc.go). The
// policy names the WebSocket's own URLs as well as 'self', which some
// browsers don't take to cover ws: and wss:.
func (s *Server) securityHeaders(h http.Header, r *http.Request) {
	ws := "ws://" + r.Host
	if s.scheme(r) == "https" {
		ws = "wss://" + r.Host
	}

	// Strict-Transport-Security tells a browser to use HTTPS for the host
	// from now on. Not for an IP address (browsers ignore it there) nor
	// for localhost, where it would hold for every other server the user
	// runs on their own computer. A browser ignores it, too, from a
	// server whose certificate it warned about.
	if r.TLS != nil {
		if host := hostOnly(r.Host); net.ParseIP(host) == nil && !strings.EqualFold(host, "localhost") {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
	}

	h.Set("Content-Security-Policy", "default-src 'self'; connect-src 'self' "+ws+
		"; frame-ancestors 'none'; base-uri 'none'; form-action 'none'; object-src 'none'")
	h.Set("X-Frame-Options", "DENY")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Server", "govax")
}

// knownHost reports whether a request's Host header (a name or an
// address, perhaps with a port) is one the server answers to (doc.go):
// an IP address, "localhost", or one of Config.Hosts.
func (s *Server) knownHost(hostport string) bool {
	host := hostOnly(hostport)

	if net.ParseIP(host) != nil || strings.EqualFold(host, "localhost") {
		return true
	}

	for _, h := range s.cfg.Hosts {
		if strings.EqualFold(host, h) {
			return true
		}
	}

	return false
}

// originAllowed reports whether a page at origin may open a terminal
// (doc.go): none (not a browser), the server's own as the request
// reached it, or one of Config.Origins.
func (s *Server) originAllowed(origin string, r *http.Request) bool {
	if origin == "" {
		return true
	}

	if u, err := url.Parse(origin); err == nil && u.Scheme == s.scheme(r) && strings.EqualFold(u.Host, r.Host) && u.Path == "" {
		return true
	}

	for _, o := range s.cfg.Origins {
		if strings.EqualFold(strings.TrimSuffix(o, "/"), origin) {
			return true
		}
	}

	return false
}

// hostOnly is a Host header's host, without its port or an IPv6
// address's brackets.
func hostOnly(hostport string) string {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}

	return strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
}

// peerAddress is the address a request's connection comes from, without
// its port.
func peerAddress(r *http.Request) string {
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}

	return r.RemoteAddr
}

// proxy reports whether address is one of Config.Proxies.
func (s *Server) proxy(address string) bool {
	a, err := netip.ParseAddr(address)
	if err != nil {
		return false
	}

	a = a.Unmap()

	for _, p := range s.cfg.Proxies {
		if p.Contains(a) {
			return true
		}
	}

	return false
}

// clientAddress is the address of the client a request is from: the
// connection's, or, when that is a proxy's (Config.Proxies), the address
// the proxies' X-Forwarded-For says, read from its end (where the last
// proxy wrote it) back past the proxies' own (doc.go's "Behind a
// proxy"). Entries before the first that isn't a proxy's are the
// client's to choose, so aren't believed.
func (s *Server) clientAddress(r *http.Request) string {
	address := peerAddress(r)
	if !s.proxy(address) {
		return address
	}

	var hops []string
	for _, v := range r.Header.Values("X-Forwarded-For") {
		hops = append(hops, strings.Split(v, ",")...)
	}

	for i := len(hops) - 1; i >= 0; i-- {
		hop := strings.TrimSpace(hops[i])

		a, err := netip.ParseAddr(hop)
		if err != nil {
			break
		}

		address = a.Unmap().String()
		if !s.proxy(address) {
			break
		}
	}

	return address
}

// scheme is "https" or "http": how the browser reached the server, the
// connection's own, or, from a proxy, what its X-Forwarded-Proto says
// (the proxy may speak HTTPS to the browser and HTTP to govax).
func (s *Server) scheme(r *http.Request) string {
	if r.TLS != nil {
		return "https"
	}

	if s.proxy(peerAddress(r)) {
		protos := r.Header.Values("X-Forwarded-Proto")
		if len(protos) > 0 {
			parts := strings.Split(protos[len(protos)-1], ",")
			if strings.EqualFold(strings.TrimSpace(parts[len(parts)-1]), "https") {
				return "https"
			}
		}
	}

	return "http"
}

// upgrade answers GET /terminal: the checks (origin, the WebSocket's
// headers, the pending limits), then the connection taken over from
// net/http and served on a goroutine of its own.
func (s *Server) upgrade(w http.ResponseWriter, r *http.Request) {
	address := s.clientAddress(r)

	if !s.originAllowed(r.Header.Get("Origin"), r) {
		s.problem(Problem{Kind: ProblemOrigin, Address: address, Detail: r.Header.Get("Origin")})
		http.Error(w, "origin not allowed", http.StatusForbidden)

		return
	}

	key, err := websocket.CheckUpgrade(r.Method, r.Header)
	switch {
	case errors.Is(err, websocket.ErrVersion):
		w.Header().Set("Sec-WebSocket-Version", websocket.Version)
		http.Error(w, "unsupported WebSocket version", http.StatusUpgradeRequired)

		return
	case err != nil:
		http.Error(w, "a WebSocket upgrade is expected here", http.StatusBadRequest)

		return
	}

	if s.full(address) {
		s.problem(Problem{Kind: ProblemPending, Address: address})
		http.Error(w, "too many connections waiting to log in", http.StatusServiceUnavailable)

		return
	}

	conn, rw, err := http.NewResponseController(w).Hijack()
	if err != nil {
		http.Error(w, "the connection can't be taken over", http.StatusInternalServerError)

		return
	}

	// The connection is the server's now, with no deadline of net/http's
	// but the login grace. It is a terminal's, counted by the pending
	// limits from here, and no longer among the connections that aren't
	// (connlimit.go).
	_ = conn.SetDeadline(time.Now().Add(s.cfg.LoginGrace))

	freeConnection(conn)

	if !s.admit(conn, address) {
		_ = conn.Close()

		return
	}

	if line, ok := s.upgradeLine(conn, rw.Reader, key, address); ok {
		s.serveLine(line)
	}
}

// upgradeLine answers an admitted connection's upgrade, and returns the
// connection as a terminal line, or false when the answer couldn't be
// written, the connection closed and its place given up. br is what
// net/http had read from the connection.
func (s *Server) upgradeLine(conn net.Conn, br *bufio.Reader, key, address string) (*Line, bool) {
	line := newLine(address, s.writeLimit())

	ws, err := websocket.Upgrade(conn, br, key, websocket.Options{MaxMessage: maxMessage, OnPong: line.pong})
	if err != nil {
		s.release(conn)
		_ = conn.Close()
		s.wg.Done()

		return nil, false
	}

	line.attach(ws, conn)
	line.shutdown = &s.down

	return line, true
}

// serveLine serves a line upgradeLine made, on a goroutine of its own:
// its reader (pump) and its session.
//
// The browser has had the upgrade's answer by now, and Close may have
// come since. Close tells of the shutdown each line it knows; one whose
// upgrade wasn't finished it leaves for here, so that such a page is
// told "shutdown" as the others are, and isn't cut off as if the network
// had failed.
func (s *Server) serveLine(line *Line) {
	conn := line.conn

	s.mu.Lock()
	closed := s.closed
	if !closed {
		s.pendingLines[conn] = line
	}
	s.mu.Unlock()

	if closed {
		line.goingAway()
	}

	go func() {
		defer s.wg.Done()

		pumped := make(chan struct{})

		go func() {
			defer close(pumped)

			line.pump()
		}()

		s.session(line)

		// The connection is served until its reader has stopped too.
		<-pumped
	}()
}

// closeGrace is how long the browser has to answer a close frame before
// the connection is closed anyway.
const closeGrace = 2 * time.Second

// session is a terminal connection from the upgrade to its end: the
// login dialog, the login, and the keep-alive until the line hangs up.
// The connection's pending place is given up once the dialog is over.
func (s *Server) session(line *Line) {
	defer s.release(line.conn)

	address := line.Address()
	s.event("terminal connection from %s", address)

	if s.cfg.Connected != nil {
		s.cfg.Connected(line)
	}

	dialog := s.runDialog
	if s.cfg.Dialog != nil {
		dialog = s.cfg.Dialog
	}

	username, err := dialog(line)
	if err != nil {
		if !line.HungUp() {
			line.refuse("")
		}

		s.event("no login from %s: %v", address, err)

		return
	}

	line.mu.Lock()
	line.username = strings.ToUpper(strings.TrimSpace(username))
	line.mu.Unlock()

	// Logged in or not, the connection is no longer a pending one, and
	// has no deadline.
	_ = line.conn.SetDeadline(time.Time{})
	s.release(line.conn)

	if err := s.cfg.Login(line); err != nil {
		s.event("login refused for %s from %s: %s", line.Username(), address, err)
		line.refuse(err.Error())

		return
	}

	s.event("login %s from %s", line.Username(), address)

	s.keepAlive(line)

	s.event("connection closed for %s from %s", line.Username(), address)
}

// writeLimit is how long one write to a browser may take: as long as the
// keep-alive gives a browser to answer (KeepAliveInterval times
// KeepAliveMax), after which a browser that hasn't taken the bytes is as
// gone as one that hasn't answered.
func (s *Server) writeLimit() time.Duration {
	return s.cfg.KeepAliveInterval * time.Duration(s.cfg.KeepAliveMax)
}

// keepAlive pings the browser every Config.KeepAliveInterval until the
// line hangs up. After Config.KeepAliveMax intervals with no pong (a
// browser answers a ping by itself), the connection is taken to be lost:
// a network that dropped it silently would otherwise leave the session
// waiting for keys that will never come (sshline's rule).
func (s *Server) keepAlive(line *Line) {
	ticker := time.NewTicker(s.cfg.KeepAliveInterval)
	defer ticker.Stop()

	var (
		last   uint64
		pinged bool
		missed int
	)

	for {
		select {
		case <-line.hungUp:
			return

		case <-ticker.C:
			if pinged && line.answered.Load() == last {
				if missed++; missed >= s.cfg.KeepAliveMax {
					line.lost()

					return
				}
			} else {
				missed = 0
			}

			last, pinged = line.answered.Load(), true
			_ = line.send(func() error { return line.ws.Ping(nil) })
		}
	}
}
