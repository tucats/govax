package webline

import (
	"net"
	"sync"
	"time"

	"github.com/tucats/govax/internal/breakin"
)

// The connections that aren't a terminal's (docs/SECURITY.md, finding
// S6-8).
//
// The pending limits count the connections that have asked for a
// terminal and not yet logged in. Every other connection to the server
// is one that has asked for nothing yet, or for one of the page's files,
// and net/http serves as many of those as are opened. Each holds a file
// descriptor of the govax process, which every session shares: a client
// that opens thousands, and says nothing on them, or reads its replies a
// byte at a time, leaves the process with none for a container, a host
// file, or another login.
//
// So the server counts such connections from the accept, in all
// (Config.MaxConnections) and by address (Config.MaxConnectionsPerAddress),
// and closes one past a limit at once, with no reply: an answer would
// cost what the limit is there to save. A connection's place is given
// back when it closes, or when it becomes a terminal's (the upgrade),
// since the terminals have their own limits: the pending limits before a
// login, and the terminal units after. The time limits end the
// connections that only wait: readHeaderTimeout for a request,
// idleTimeout between requests, and Config.WriteTimeout for a reply.
//
// The address is the connection's own, the only one known before a
// request is read. A proxy's (Config.Proxies) stands for all its
// clients, so the limit by address passes it, and the proxy is where
// each client's connections are limited.

// The connection limits when Config gives none, and the time a reply may
// take to write (govax's choices). A browser opens up to six connections
// for a page's files, and several users may share an address.
const (
	DefaultMaxConnections           = 256
	DefaultMaxConnectionsPerAddress = 64
	DefaultWriteTimeout             = 30 * time.Second
)

// connectionProblemInterval is the least time between two reports of a
// connection refused at a limit. A flood refuses thousands, and one
// report tells the operator what is happening.
const connectionProblemInterval = time.Minute

// limitListener is a listener whose connections the Server counts, and
// that closes the ones past a limit.
type limitListener struct {
	net.Listener
	s *Server
}

// Accept returns the next connection that the limits allow.
func (l *limitListener) Accept() (net.Conn, error) {
	for {
		conn, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}

		if counted, ok := l.s.count(conn); ok {
			return counted, nil
		}

		_ = conn.Close()
	}
}

// countedConn is a connection that holds a place among the Server's
// connections until it is closed or freed.
type countedConn struct {
	net.Conn

	once    sync.Once
	release func()
}

// Close closes the connection and gives its place back.
func (c *countedConn) Close() error {
	c.free()

	return c.Conn.Close()
}

// free gives the connection's place back, once.
func (c *countedConn) free() { c.once.Do(c.release) }

// CloseWrite closes the connection's sending side, when it has one:
// net/http ends a refused request so, for the client to read the reply.
func (c *countedConn) CloseWrite() error {
	if cw, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return cw.CloseWrite()
	}

	return nil
}

// connectionSource is the address a connection comes from, without its
// port.
func connectionSource(conn net.Conn) string {
	address := conn.RemoteAddr().String()

	if host, _, err := net.SplitHostPort(address); err == nil {
		address = host
	}

	return address
}

// count gives conn a place among the connections, and returns it as a
// connection that gives the place back; or false when a limit is
// reached, which is told as a Problem, at most one a minute.
func (s *Server) count(conn net.Conn) (net.Conn, bool) {
	// The count is by source, as the break-in database's is: an IPv6
	// address by its /64 network, since one client has the whole of it.
	address := connectionSource(conn)
	source := breakin.SourceAddress(address)

	// A proxy's connections are its clients'.
	limited := !s.proxy(address)

	s.mu.Lock()

	if s.conns >= s.cfg.MaxConnections || (limited && s.connsPerAddress[source] >= s.cfg.MaxConnectionsPerAddress) {
		now := time.Now()
		tell := now.Sub(s.connProblemAt) >= connectionProblemInterval

		if tell {
			s.connProblemAt = now
		}

		s.mu.Unlock()

		if tell {
			s.problem(Problem{Kind: ProblemConnections, Address: address})
		}

		return nil, false
	}

	s.conns++

	if limited {
		s.connsPerAddress[source]++
	}

	s.mu.Unlock()

	return &countedConn{Conn: conn, release: func() {
		s.mu.Lock()
		defer s.mu.Unlock()

		s.conns--

		if limited {
			if s.connsPerAddress[source]--; s.connsPerAddress[source] <= 0 {
				delete(s.connsPerAddress, source)
			}
		}
	}}, true
}

// connections is how many connections hold a place now.
func (s *Server) connections() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.conns
}

// freeConnection gives back the place of conn, a connection net/http
// has handed over (a terminal's upgrade). conn may be the counted
// connection itself or one over it: TLS's, over the connection that
// tells plain HTTP from TLS (redirect.go).
func freeConnection(conn net.Conn) {
	for conn != nil {
		switch c := conn.(type) {
		case *countedConn:
			c.free()

			return
		case interface{ NetConn() net.Conn }:
			conn = c.NetConn()
		default:
			return
		}
	}
}
