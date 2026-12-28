package webline

import (
	"bytes"
	"fmt"
	"net"
	"strings"
	"sync"
)

// The refusals that usually mean the listener's configuration needs
// fixing (docs/planning/PHASE-185 - console logins.md, D.16): a request
// for a host the server doesn't know, a page from an origin it doesn't
// allow, a TLS handshake that failed, and the limits on connections
// waiting to log in, reached. Each is a Problem, told to
// Config.Problem; with none, it is an Event's line like the rest.

// ProblemKind is what a Problem refused.
type ProblemKind int

const (
	// ProblemHost is a request whose Host isn't an IP address,
	// "localhost", or one of Config.Hosts. Detail is the Host.
	ProblemHost ProblemKind = iota + 1

	// ProblemOrigin is a terminal asked for by a page from an origin
	// that isn't the server's own or one of Config.Origins. Detail is
	// the origin ("" for a request with none).
	ProblemOrigin

	// ProblemTLS is a TLS handshake that failed, such as one with a
	// client that doesn't trust the server's certificate. Detail is the
	// handshake's error, Go's text. Plain HTTP at an HTTPS port isn't
	// one: it is answered with a redirect (redirect.go).
	ProblemTLS

	// ProblemPending is a terminal refused because the connections
	// waiting to log in, from anywhere or from its address, are at
	// their limit (Config.MaxPending, Config.MaxPendingPerAddress).
	ProblemPending

	// ProblemConnections is a connection closed as it was accepted
	// because the connections that aren't a terminal's, from anywhere
	// or from its address, are at their limit (Config.MaxConnections,
	// Config.MaxConnectionsPerAddress). It is told at most once a
	// minute.
	ProblemConnections
)

// Problem is a request the listener refused (see above).
type Problem struct {
	Kind ProblemKind

	// Address is the client's address, without its port.
	Address string

	// Detail is what was refused, by Kind.
	Detail string
}

// String is the Problem as an Event's line.
func (p Problem) String() string {
	switch p.Kind {
	case ProblemHost:
		return fmt.Sprintf("request refused to %s: unknown host %q", p.Address, p.Detail)
	case ProblemOrigin:
		return fmt.Sprintf("terminal refused to %s: origin %q", p.Address, p.Detail)
	case ProblemTLS:
		return fmt.Sprintf("TLS handshake from %s failed: %s", p.Address, p.Detail)
	case ProblemPending:
		return fmt.Sprintf("terminal refused to %s: too many connections waiting to log in", p.Address)
	case ProblemConnections:
		return fmt.Sprintf("connection refused to %s: too many connections", p.Address)
	}

	return fmt.Sprintf("request refused to %s", p.Address)
}

// problem tells of p: to Config.Problem, or else as an Event.
func (s *Server) problem(p Problem) {
	if s.cfg.Problem != nil {
		s.cfg.Problem(p)

		return
	}

	s.event("%s", p)
}

// tlsErrorPrefix begins the line net/http logs for a failed handshake,
// before the client's address and port, ": ", and the error.
const tlsErrorPrefix = "http: TLS handshake error from "

// errorLog is the HTTP server's ErrorLog's writer: a failed TLS
// handshake is a Problem, and the rest of what net/http logs (a
// client's broken requests) is dropped, as no business of the
// operator's. A handshake that ended because the client closed the
// connection before saying anything ("EOF": a browser's spare
// connection, opened ahead and never used) is no refusal, and is
// dropped too, as is plain HTTP answered with a redirect
// (errPlainHTTP).
type errorLog struct {
	s *Server

	mu      sync.Mutex
	partial []byte
}

func (e *errorLog) Write(p []byte) (int, error) {
	e.mu.Lock()
	e.partial = append(e.partial, p...)

	var lines []string

	for {
		i := bytes.IndexByte(e.partial, '\n')
		if i < 0 {
			break
		}

		lines = append(lines, string(e.partial[:i]))
		e.partial = e.partial[i+1:]
	}
	e.mu.Unlock()

	for _, line := range lines {
		if p, ok := tlsProblem(line); ok {
			e.s.problem(p)
		}
	}

	return len(p), nil
}

// tlsProblem is the Problem in one line of net/http's log, if it tells
// of a failed handshake that is a refusal (errorLog).
func tlsProblem(line string) (Problem, bool) {
	rest, ok := strings.CutPrefix(line, tlsErrorPrefix)
	if !ok {
		return Problem{}, false
	}

	// The address and port, then ": " and the error. An IPv6 address's
	// colons are within its brackets, so the first ": " ends it.
	addr, detail, ok := strings.Cut(rest, ": ")
	if !ok || detail == "EOF" || detail == errPlainHTTP.Error() {
		return Problem{}, false
	}

	if host, _, err := net.SplitHostPort(addr); err == nil {
		addr = host
	}

	return Problem{Kind: ProblemTLS, Address: addr, Detail: detail}, true
}
