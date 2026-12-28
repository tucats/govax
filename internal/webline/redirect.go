package webline

import (
	"bufio"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

// Plain HTTP at the HTTPS port. A browser given a bare "host:port" tries
// http:// first, and an HTTPS server would refuse it: net/http answers
// with a 400 that tells the user only that they spoke the wrong
// protocol. Instead, the server listens through a redirectListener,
// which hands net/http each connection as TLS over a sniffConn. The
// sniffConn looks at the first bytes the client sends, which the TLS
// handshake reads first. A TLS handshake begins with a record whose
// first byte is 22; an HTTP request begins with its method. For an HTTP
// request the sniffConn reads the request, answers it with a redirect
// to the same host, port, and path over https://, and fails the
// handshake with errPlainHTTP. net/http then closes the connection, and
// logs the failure, which errorLog drops: the request was answered, so
// it isn't a refusal. Anything else goes on to TLS unchanged.
//
// net/http sets the handshake's deadline on the connection before the
// first read, so the plain request is read under the same time limit
// as a handshake, and Close closes a connection still being read, as it
// closes any handshake under way.

// errPlainHTTP ends the TLS handshake of a connection that spoke plain
// HTTP and was answered (sniffConn.Read).
var errPlainHTTP = errors.New("plain HTTP answered with a redirect to HTTPS")

// redirectListener is the listener an HTTPS server accepts from: each
// connection is TLS, with config, over a sniffConn.
type redirectListener struct {
	net.Listener
	s      *Server
	config *tls.Config
}

func (l *redirectListener) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}

	return tls.Server(&sniffConn{Conn: conn, s: l.s}, l.config), nil
}

// sniffConn is a connection to an HTTPS server that answers plain HTTP
// with a redirect (above).
type sniffConn struct {
	net.Conn
	s *Server

	// r reads the connection once its first bytes have been looked at;
	// nil before the first Read.
	r *bufio.Reader
}

// sniffLength is how many bytes tell an HTTP request from TLS: as many
// as a TLS record's header, and as many as net/http looks at to tell
// the same (the first five of a request's line).
const sniffLength = 5

// NetConn is the connection beneath, for freeConnection.
func (c *sniffConn) NetConn() net.Conn { return c.Conn }

func (c *sniffConn) Read(p []byte) (int, error) {
	if c.r == nil {
		c.r = bufio.NewReader(c.Conn)

		first, err := c.r.Peek(sniffLength)
		if err == nil && looksLikeHTTP(first) {
			c.redirect()

			return 0, errPlainHTTP
		}

		if len(first) == 0 && err != nil {
			// Nothing came: an EOF (a browser's spare connection, closed
			// unused) or the deadline. Peek has taken the error from
			// the reader, so it is given here.
			return 0, err
		}
	}

	return c.r.Read(p)
}

// looksLikeHTTP reports whether a connection's first bytes are the
// start of an HTTP request, by the methods a browser sends (and
// net/http looks for).
func looksLikeHTTP(first []byte) bool {
	switch string(first) {
	case "GET /", "HEAD ", "POST ", "PUT /", "OPTIO":
		return true
	}

	return false
}

// redirect reads the plain HTTP request at the start of the connection
// and answers it: with a redirect to https:// at a host the server
// answers to, with a refusal at one it doesn't (as ServeHTTP refuses
// one), and with 400 when the request can't be read.
func (c *sniffConn) redirect() {
	req, err := http.ReadRequest(bufio.NewReader(io.LimitReader(c.r, maxHeaderBytes)))
	if err != nil {
		c.reply(http.StatusBadRequest, nil, "bad request\n")

		return
	}

	req.RemoteAddr = c.RemoteAddr().String()

	if !c.s.knownHost(req.Host) {
		c.s.problem(Problem{Kind: ProblemHost, Address: c.s.clientAddress(req), Detail: req.Host})
		c.reply(http.StatusForbidden, nil, "unknown host\n")

		return
	}

	// The same port: the server speaks HTTPS where the client spoke
	// HTTP. A Host with no port names the port the client reached.
	hostport := req.Host
	if _, _, err := net.SplitHostPort(hostport); err != nil {
		if _, port, err := net.SplitHostPort(c.LocalAddr().String()); err == nil {
			hostport = net.JoinHostPort(hostOnly(hostport), port)
		}
	}

	location := "https://" + hostport + req.URL.RequestURI()

	// 302, not 301: a browser keeps a 301 for good, and would go on
	// asking for https:// at this port if the operator later served
	// plain HTTP there. A host name's Strict-Transport-Security, given
	// once the browser reaches the page, makes it use https:// itself.
	c.reply(http.StatusFound, http.Header{"Location": {location}},
		fmt.Sprintf("This server speaks HTTPS: %s\n", location))
}

// reply writes a response to the plain request, closing the connection.
func (c *sniffConn) reply(status int, header http.Header, body string) {
	if header == nil {
		header = http.Header{}
	}

	header.Set("Content-Type", "text/plain; charset=utf-8")
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Cache-Control", "no-store")
	header.Set("Server", "govax")

	resp := &http.Response{
		StatusCode:    status,
		ProtoMajor:    1,
		ProtoMinor:    1,
		Header:        header,
		Body:          io.NopCloser(strings.NewReader(body)),
		ContentLength: int64(len(body)),
		Close:         true,
	}

	_ = c.SetWriteDeadline(time.Now().Add(readHeaderTimeout))
	_ = resp.Write(c.Conn)
}
