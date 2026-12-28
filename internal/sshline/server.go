package sshline

import (
	"crypto"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/tucats/govax/internal/breakin"
	"github.com/tucats/govax/internal/forksafe"

	"golang.org/x/crypto/ssh"
)

// The limits before login (doc.go), by default: govax's choices
// (docs/planning/PHASE-147 - SSH.md, Decision 2).
const (
	// DefaultLoginGrace is how long a connection has from its accept to
	// its "shell" request. OpenSSH allows 120 seconds.
	DefaultLoginGrace = 60 * time.Second

	// DefaultMaxPending is how many connections may be between accept and
	// login at once, as OpenSSH's MaxStartups.
	DefaultMaxPending = 10

	// DefaultMaxPendingPerAddress is how many of those may come from one
	// address.
	DefaultMaxPendingPerAddress = 3

	// DefaultMaxAuthTries is how many tries a connection has to
	// authenticate: VMS's LGI_RETRY_LIM, 3.
	DefaultMaxAuthTries = 3

	// DefaultFailureDelay is how long a failed try waits before its reply
	// (govax's choice).
	DefaultFailureDelay = breakin.DefaultDelay

	// DefaultKeepAliveInterval and DefaultKeepAliveMax are how often a
	// logged-in client is asked whether it is still there, and how many
	// intervals may pass unanswered before its connection is taken to be
	// lost (keepAlive).
	DefaultKeepAliveInterval = 30 * time.Second
	DefaultKeepAliveMax      = 3
)

// The break-in rules are internal/breakin's, which every listener
// shares (docs/planning/PHASE-180 - web login dialog.md, Decision 4);
// these names are sshline's for them.

// AuthResult is Config.Authenticate's verdict on a username and password
// (breakin.Result).
type AuthResult = breakin.Result

// The verdicts.
const (
	AuthOK            = breakin.OK
	AuthWrongPassword = breakin.WrongPassword
	AuthUnknownUser   = breakin.UnknownUser
	AuthRefused       = breakin.Refused
)

// BreakIn is the break-in rules' parameters (breakin.Rules).
type BreakIn = breakin.Rules

// The parameters' defaults.
const (
	DefaultBreakInLimit  = breakin.DefaultLimit
	DefaultBreakInWindow = breakin.DefaultWindow
	DefaultBreakInHide   = breakin.DefaultHide
)

// AlarmKind is the kind of event Config.Alarm is told of
// (breakin.AlarmKind).
type AlarmKind = breakin.AlarmKind

// The events an alarm is raised for.
const (
	AlarmEvasion = breakin.AlarmEvasion
	AlarmRefused = breakin.AlarmRefused
)

// serverVersion is the server's identification string, which names no
// build, so as not to tell a caller which flaws it might have.
const serverVersion = "SSH-2.0-govax"

// Config is what a Server is given.
type Config struct {
	// HostKey is the server's private key (an ed25519.PrivateKey, or any
	// key the ssh package can sign with).
	HostKey crypto.Signer

	// Checker, if not nil, checks each try: the break-in database and the
	// one check at a time that every listener of a system shares
	// (internal/breakin). When it is nil, the server makes its own from
	// Authenticate, BreakIn, FailureDelay, Event, and Alarm.
	Checker *breakin.Checker

	// Authenticate checks a password for username (uppercased), for a
	// server with no Checker. It is called for one try at a time, across
	// the server: each may take much memory and time (an Argon2id hash).
	Authenticate func(username, password string) AuthResult

	// Login logs in the terminal session on line: it returns once the
	// session's process exists, or with the refusal, whose text the client
	// is sent before the connection closes. It runs on the connection's
	// goroutine.
	Login func(line *Line) error

	// The limits before login (doc.go); 0 for each one's default.
	LoginGrace           time.Duration
	MaxPending           int
	MaxPendingPerAddress int
	MaxAuthTries         int

	// Banner, if not nil, is the text shown to a client before it gives
	// its password (SYS$ANNOUNCE's); "" for none. It may be called on any
	// connection's goroutine.
	Banner func() string

	// FailureDelay is how long a failed try waits before its reply, and
	// BreakIn the break-in rules' parameters (internal/breakin), for a
	// server with no Checker; 0 for each default.
	FailureDelay time.Duration
	BreakIn      BreakIn

	// KeepAliveInterval and KeepAliveMax are the keep-alive's (keepAlive);
	// 0 for each one's default.
	KeepAliveInterval time.Duration
	KeepAliveMax      int

	// Event, if not nil, is told of what happens, a line of text each:
	// logins, their refusals and ends, failed tries, and evasions. It is
	// called on connections' goroutines, and must be safe for that.
	Event func(text string)

	// Alarm, if not nil, is told of the events a security alarm is
	// raised for: a break-in evasion beginning (AlarmEvasion) and a
	// login refused under one (AlarmRefused), with the username ("" for
	// an evasion of every user from address) and the client's address.
	// It is called on connections' goroutines, and must be safe for
	// that.
	Alarm func(kind AlarmKind, username, address string)

	// keepAliveTicks and keepAliveAnswered are a test's. With the first,
	// the keep-alive takes its intervals' ends from the channel in place
	// of a ticker's; the second is called at each answer of the
	// client's. A test of the keep-alive's count makes the ticks itself,
	// each when the answer before it has come, and so doesn't depend on
	// how soon a busy host lets a client answer.
	keepAliveTicks    <-chan time.Time
	keepAliveAnswered func()
}

// Server is an SSH listener (doc.go).
type Server struct {
	cfg    Config
	sshCfg *ssh.ServerConfig

	// checker checks each try (Config.Checker, or the server's own).
	checker *breakin.Checker

	mu       sync.Mutex
	listener net.Listener
	closed   bool

	// pending are the connections not yet logged in, and the address of
	// each; perAddress counts them by address.
	pending    map[net.Conn]string
	perAddress map[string]int

	wg sync.WaitGroup
}

// usernameKey is where a connection's Permissions keep the username it
// authenticated as.
const usernameKey = "govax-username"

// New returns a Server with cfg, or an error for a Config that lacks
// something.
func New(cfg Config) (*Server, error) {
	switch {
	case cfg.HostKey == nil:
		return nil, errors.New("sshline: no host key")
	case cfg.Checker == nil && cfg.Authenticate == nil:
		return nil, errors.New("sshline: no Authenticate function")
	case cfg.Login == nil:
		return nil, errors.New("sshline: no Login function")
	}

	cfg.LoginGrace = orDefault(cfg.LoginGrace, DefaultLoginGrace)
	cfg.MaxPending = orDefault(cfg.MaxPending, DefaultMaxPending)
	cfg.MaxPendingPerAddress = orDefault(cfg.MaxPendingPerAddress, DefaultMaxPendingPerAddress)
	cfg.MaxAuthTries = orDefault(cfg.MaxAuthTries, DefaultMaxAuthTries)
	cfg.FailureDelay = orDefault(cfg.FailureDelay, DefaultFailureDelay)
	cfg.KeepAliveInterval = orDefault(cfg.KeepAliveInterval, DefaultKeepAliveInterval)
	cfg.KeepAliveMax = orDefault(cfg.KeepAliveMax, DefaultKeepAliveMax)

	signer, err := ssh.NewSignerFromSigner(cfg.HostKey)
	if err != nil {
		return nil, fmt.Errorf("sshline: the host key: %w", err)
	}

	checker := cfg.Checker
	if checker == nil {
		checker, err = breakin.New(breakin.Config{
			Rules: cfg.BreakIn, Authenticate: cfg.Authenticate, Delay: cfg.FailureDelay,
			Event: cfg.Event, Alarm: cfg.Alarm,
		})
		if err != nil {
			return nil, err
		}
	}

	s := &Server{cfg: cfg, pending: map[net.Conn]string{}, perAddress: map[string]int{}, checker: checker}

	// Password and keyboard-interactive are the only methods offered:
	// with no public key callback, no other is.
	// The algorithms are the package's supported ones, which leave out
	// those it calls insecure; its defaults would offer two of them, a
	// SHA-1 key exchange and a 96-bit MAC (the security review, Phase 147
	// subtask 10).
	supported := ssh.SupportedAlgorithms()

	s.sshCfg = &ssh.ServerConfig{
		Config: ssh.Config{
			KeyExchanges: supported.KeyExchanges,
			Ciphers:      supported.Ciphers,
			MACs:         supported.MACs,
		},
		ServerVersion:               serverVersion,
		MaxAuthTries:                cfg.MaxAuthTries,
		PasswordCallback:            s.password,
		KeyboardInteractiveCallback: s.keyboardInteractive,
	}

	if cfg.Banner != nil {
		s.sshCfg.BannerCallback = func(ssh.ConnMetadata) string { return cfg.Banner() }
	}
	s.sshCfg.AddHostKey(signer)

	return s, nil
}

// event tells Config.Event of what happened.
func (s *Server) event(format string, args ...any) {
	if s.cfg.Event != nil {
		s.cfg.Event(fmt.Sprintf(format, args...))
	}
}

// orDefault is v, or def when v is 0.
func orDefault[T int | time.Duration](v, def T) T {
	if v == 0 {
		return def
	}

	return v
}

// normalUsername is a username as govax's accounts have it: trimmed and
// uppercased.
func normalUsername(name string) string { return strings.ToUpper(strings.TrimSpace(name)) }

// errAuthFailed is every refused try's error: the client learns nothing
// of why.
var errAuthFailed = errors.New("authentication failed")

// password is the ssh package's password callback.
func (s *Server) password(meta ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
	return s.check(meta, string(password))
}

// keyboardInteractive is the ssh package's keyboard-interactive callback:
// one question, "Password:", its answer not echoed.
func (s *Server) keyboardInteractive(meta ssh.ConnMetadata, client ssh.KeyboardInteractiveChallenge) (*ssh.Permissions, error) {
	answers, err := client("", "", []string{"Password: "}, []bool{false})
	if err != nil {
		return nil, err
	}

	if len(answers) != 1 {
		return nil, errAuthFailed
	}

	return s.check(meta, answers[0])
}

// check is one try at logging in (Decisions 4 and 5), the Checker's
// (internal/breakin): refused at once while its source is in evasion,
// otherwise the password's verdict, a failure counted against its
// source, and a refusal reported only after the Checker's delay.
func (s *Server) check(meta ssh.ConnMetadata, password string) (*ssh.Permissions, error) {
	username := normalUsername(meta.User())

	if !s.checker.Check(username, hostOf(meta.RemoteAddr()), password) {
		return nil, errAuthFailed
	}

	return &ssh.Permissions{Extensions: map[string]string{usernameKey: username}}, nil
}

// hostOf is addr's host, without its port.
func hostOf(addr net.Addr) string {
	if addr == nil {
		return ""
	}

	host, _, err := net.SplitHostPort(addr.String())
	if err != nil {
		return addr.String()
	}

	return host
}

// Serve accepts connections on l until Close, each served on a goroutine
// of its own. It returns nil after Close, or the listener's error. A
// Serve called after Close (the goroutine that calls it started late)
// closes l at once and returns nil, as a Serve that Close ended does:
// Close didn't know the listener, so nothing else would close it.
func (s *Server) Serve(l net.Listener) error {
	// No host program started as a connection is accepted may inherit it
	// (internal/forksafe).
	l = forksafe.Listener(l)

	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		_ = l.Close()

		return nil
	}

	s.listener = l
	s.mu.Unlock()

	for {
		conn, err := l.Accept()
		if err != nil {
			if s.isClosed() {
				return nil
			}

			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				continue
			}

			return err
		}

		if !s.admit(conn) {
			_ = conn.Close()

			continue
		}

		s.wg.Go(func() { s.serve(conn) })
	}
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

// Close stops the listener and closes every connection not yet logged in
// (a shutdown's first step). Sessions already logged in are not touched:
// their lines close as their processes end (Wait waits for them).
func (s *Server) Close() error {
	s.mu.Lock()
	s.closed = true
	l := s.listener

	for conn := range s.pending {
		_ = conn.Close()
	}
	s.mu.Unlock()

	var err error
	if l != nil {
		err = l.Close()
	}

	return err
}

// Wait waits until every connection the server accepted has ended: after
// Close, and once the sessions logged in have been ended.
func (s *Server) Wait() { s.wg.Wait() }

func (s *Server) isClosed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.closed
}

// admit counts conn among the pending connections, or reports false when
// that would pass a limit, or the server is closed.
func (s *Server) admit(conn net.Conn) bool {
	// An IPv6 client is counted by its /64 network (docs/SECURITY.md,
	// finding S1-8).
	address := breakin.SourceAddress(hostOf(conn.RemoteAddr()))

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed || len(s.pending) >= s.cfg.MaxPending || s.perAddress[address] >= s.cfg.MaxPendingPerAddress {
		return false
	}

	s.pending[conn] = address
	s.perAddress[address]++

	return true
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

	if s.perAddress[address]--; s.perAddress[address] <= 0 {
		delete(s.perAddress, address)
	}
}

// serve is one connection, from the handshake to its end.
func (s *Server) serve(conn net.Conn) {
	defer s.release(conn)
	defer func() { _ = conn.Close() }()

	_ = conn.SetDeadline(time.Now().Add(s.cfg.LoginGrace))

	sc, channels, requests, err := ssh.NewServerConn(conn, s.sshCfg)
	if err != nil {
		return
	}

	ended := make(chan struct{})

	// Global requests (port forwarding among them) are all refused.
	go ssh.DiscardRequests(requests)

	username := sc.Permissions.Extensions[usernameKey]

	var line *Line

	for nc := range channels {
		if nc.ChannelType() != "session" {
			_ = nc.Reject(ssh.UnknownChannelType, "only a terminal session is offered")

			continue
		}

		if line != nil {
			_ = nc.Reject(ssh.Prohibited, "only one session a connection")

			continue
		}

		ch, reqs, err := nc.Accept()
		if err != nil {
			return
		}

		// A session that ends before "shell" leaves the connection to
		// open another, within its grace; a refused login has closed it.
		if line = <-s.session(conn, sc, username, ch, reqs); line != nil {
			go s.keepAlive(sc, line, ended)
		}
	}

	// The channels end when the connection does.
	close(ended)

	if line != nil {
		line.lost()

		// A refused login's end was told with its refusal.
		if line.status.Load() != 1 {
			s.event("connection closed for %s from %s", line.username, line.address)
		}
	}
}

// keepAlive asks the client whether it is still there, every
// Config.KeepAliveInterval once logged in (a "keepalive@openssh.com"
// request, which any client answers, if only to refuse it). After
// Config.KeepAliveMax intervals with the question unanswered, the
// connection is taken to be lost: a network that dropped it silently
// would otherwise leave the session waiting for keys that will never come
// (govax's choice, as OpenSSH's ClientAliveInterval and
// ClientAliveCountMax). It returns when ended is closed.
func (s *Server) keepAlive(sc *ssh.ServerConn, line *Line, ended <-chan struct{}) {
	ticks := s.cfg.keepAliveTicks
	if ticks == nil {
		ticker := time.NewTicker(s.cfg.KeepAliveInterval)
		defer ticker.Stop()

		ticks = ticker.C
	}

	answered := make(chan struct{}, 1)
	asking := false
	missed := 0

	for {
		select {
		case <-ended:
			return

		case <-answered:
			asking, missed = false, 0

			if s.cfg.keepAliveAnswered != nil {
				s.cfg.keepAliveAnswered()
			}

		case <-ticks:
			if !asking {
				asking = true

				go func() {
					if _, _, err := sc.SendRequest("keepalive@openssh.com", true, nil); err == nil {
						answered <- struct{}{}
					}
				}()

				continue
			}

			if missed++; missed >= s.cfg.KeepAliveMax {
				line.lost()

				return
			}
		}
	}
}

// session serves the requests of a session channel on its own goroutine.
// The channel receives the session's Line once "shell" has logged it in,
// or nil if the session ended first (the client went, or the login was
// refused).
func (s *Server) session(conn net.Conn, sc *ssh.ServerConn, username string, ch ssh.Channel, reqs <-chan *ssh.Request) <-chan *Line {
	started := make(chan *Line, 1)

	go func() {
		var (
			pty           bool
			termType      string
			columns, rows int
			line          *Line
			reported      bool
		)

		report := func(l *Line) {
			if !reported {
				reported = true
				started <- l
			}
		}
		defer report(nil)

		for req := range reqs {
			switch {
			case req.Type == "pty-req" && line == nil && !pty:
				var p ptyRequest
				if ssh.Unmarshal(req.Payload, &p) != nil {
					_ = req.Reply(false, nil)

					continue
				}

				pty, termType = true, p.Term
				columns, rows = windowSize(p.Columns, p.Rows)
				_ = req.Reply(true, nil)

			case req.Type == "window-change":
				var w windowChange
				if ssh.Unmarshal(req.Payload, &w) != nil {
					continue
				}

				if line != nil {
					line.resize(windowSize(w.Columns, w.Rows))
				} else {
					columns, rows = windowSize(w.Columns, w.Rows)
				}

			case req.Type == "shell" && line == nil:
				// Logged in or not, the connection is no longer a pending
				// one, and has no deadline. That comes before the reply:
				// a client told that its shell has started has a session,
				// which Close leaves alone. In the other order a Close
				// that came between the two found the connection still
				// among the pending ones, and closed a session whose
				// client had its answer.
				_ = conn.SetDeadline(time.Time{})
				s.release(conn)

				_ = req.Reply(true, nil)

				line = newLine(username, hostOf(sc.RemoteAddr()), ch, sc, pty, termType, columns, rows)

				if err := s.cfg.Login(line); err != nil {
					s.event("login refused for %s from %s: %s", line.username, line.address, err)
					line.refuse(err.Error())

					return
				}

				s.event("login %s from %s", line.username, line.address)

				go line.pump()
				report(line)

			default:
				// exec, subsystem, env, x11-req, agent forwarding, signal,
				// break, a second pty or shell.
				if req.WantReply {
					_ = req.Reply(false, nil)
				}
			}
		}
	}()

	return started
}

// The largest window a client may state (columns and rows): VMS's limits
// for a terminal's width and page length, as the web listener's are. A
// larger one is taken as the largest.
const (
	maxColumns = 511
	maxRows    = 255
)

// windowSize is the window that a pty-req or window-change request
// states, held to the largest. The client sends each as 32 bits, and
// what it sends becomes the terminal's width, by which buffers are sized
// and output is laid out (docs/SECURITY.md, finding S6-3).
func windowSize(columns, rows uint32) (int, int) {
	return int(min(columns, maxColumns)), int(min(rows, maxRows))
}

// ptyRequest is a "pty-req" request's payload (RFC 4254, 6.2).
type ptyRequest struct {
	Term          string
	Columns, Rows uint32
	Width, Height uint32
	Modes         string
}

// windowChange is a "window-change" request's payload (RFC 4254, 6.7).
type windowChange struct {
	Columns, Rows uint32
	Width, Height uint32
}
