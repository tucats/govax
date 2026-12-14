package websocket

import (
	"bufio"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // RFC 6455 names SHA-1 for the accept value; it is not used for security.
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/textproto"
	"strings"
)

// acceptGUID is the fixed string RFC 6455 (section 1.3) appends to a
// client's key before hashing it.
const acceptGUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

// Version is the protocol version this package speaks, the only one RFC
// 6455 defines: the value of Sec-WebSocket-Version.
const Version = "13"

// AcceptKey is the Sec-WebSocket-Accept value for a client's
// Sec-WebSocket-Key: the base64 of the SHA-1 hash of the key and
// acceptGUID.
func AcceptKey(key string) string {
	h := sha1.Sum([]byte(key + acceptGUID)) //nolint:gosec // see the import

	return base64.StdEncoding.EncodeToString(h[:])
}

// Header is what CheckUpgrade needs of a request's headers: a value by
// name, and every value of a name that may be given more than once.
// net/http's Header has both methods, so the caller passes its request's
// Header as it is.
type Header interface {
	Get(name string) string
	Values(name string) []string
}

// ErrVersion is CheckUpgrade's error for a request with a
// Sec-WebSocket-Version other than 13. The server's reply to it should be
// "426 Upgrade Required" with "Sec-WebSocket-Version: 13" (RFC 6455,
// section 4.4).
var ErrVersion = errors.New("websocket: unsupported protocol version")

// CheckUpgrade reports whether a request is a WebSocket opening
// handshake that this package can accept, and if so returns the client's
// key. An error says what is wrong; the caller replies "400 Bad Request"
// (or 426 for ErrVersion) through its HTTP server.
func CheckUpgrade(method string, h Header) (key string, err error) {
	switch {
	case method != "GET":
		return "", errors.New("websocket: the method must be GET")
	case !hasToken(h.Values("Connection"), "upgrade"):
		return "", errors.New("websocket: Connection doesn't ask for an upgrade")
	case !hasToken(h.Values("Upgrade"), "websocket"):
		return "", errors.New("websocket: Upgrade doesn't name websocket")
	case strings.TrimSpace(h.Get("Sec-WebSocket-Version")) != Version:
		return "", ErrVersion
	}

	key = strings.TrimSpace(h.Get("Sec-WebSocket-Key"))
	if raw, err := base64.StdEncoding.DecodeString(key); err != nil || len(raw) != 16 {
		return "", errors.New("websocket: Sec-WebSocket-Key isn't 16 bytes in base64")
	}

	return key, nil
}

// hasToken reports whether one of the comma-separated lists in values
// holds token, ignoring case: "Connection: keep-alive, Upgrade" holds
// "upgrade".
func hasToken(values []string, token string) bool {
	for _, v := range values {
		for part := range strings.SplitSeq(v, ",") {
			if strings.EqualFold(strings.TrimSpace(part), token) {
				return true
			}
		}
	}

	return false
}

// Upgrade completes the server's side of the handshake on conn, a
// connection taken over from an HTTP server after CheckUpgrade accepted
// its request with key: it writes the 101 reply and returns the
// connection as a WebSocket. br is the HTTP server's buffered reader for
// conn, which may already hold the client's first frames; nil if it has
// none.
func Upgrade(conn net.Conn, br *bufio.Reader, key string, opts Options) (*Conn, error) {
	reply := "HTTP/1.1 101 Switching Protocols\r\n" +
		"Upgrade: websocket\r\n" +
		"Connection: Upgrade\r\n" +
		"Sec-WebSocket-Accept: " + AcceptKey(key) + "\r\n\r\n"

	if _, err := conn.Write([]byte(reply)); err != nil {
		return nil, err
	}

	if br == nil {
		br = bufio.NewReader(conn)
	}

	return newConn(conn, br, false, opts), nil
}

// DialOptions are the request Dial makes: the Host header, the path,
// and the Origin header, which a browser always sends and a test may
// leave out (""). Header holds any other request headers, in order, each
// "Name: value".
type DialOptions struct {
	Host   string
	Path   string
	Origin string
	Header []string
}

// Dial makes the client's side of the handshake on conn, an open TCP
// connection to a WebSocket server: it sends the upgrade request, checks
// the reply, and returns the connection as a WebSocket. A reply other
// than 101 is an error that names its status line.
func Dial(conn net.Conn, d DialOptions, opts Options) (*Conn, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return nil, err
	}

	key := base64.StdEncoding.EncodeToString(raw[:])

	path := d.Path
	if path == "" {
		path = "/"
	}

	var b strings.Builder

	fmt.Fprintf(&b, "GET %s HTTP/1.1\r\nHost: %s\r\n", path, d.Host)
	b.WriteString("Upgrade: websocket\r\nConnection: Upgrade\r\n")
	fmt.Fprintf(&b, "Sec-WebSocket-Key: %s\r\nSec-WebSocket-Version: %s\r\n", key, Version)

	if d.Origin != "" {
		fmt.Fprintf(&b, "Origin: %s\r\n", d.Origin)
	}

	for _, h := range d.Header {
		b.WriteString(h + "\r\n")
	}

	b.WriteString("\r\n")

	if _, err := conn.Write([]byte(b.String())); err != nil {
		return nil, err
	}

	br := bufio.NewReader(conn)
	tp := textproto.NewReader(br)

	status, err := tp.ReadLine()
	if err != nil {
		return nil, fmt.Errorf("websocket: reading the reply: %w", err)
	}

	if fields := strings.Fields(status); len(fields) < 2 || fields[1] != "101" {
		return nil, &HandshakeError{Status: status}
	}

	h, err := tp.ReadMIMEHeader()
	if err != nil {
		return nil, fmt.Errorf("websocket: reading the reply's headers: %w", err)
	}

	switch {
	case !hasToken(h.Values("Upgrade"), "websocket"):
		return nil, errors.New("websocket: the reply's Upgrade doesn't name websocket")
	case !hasToken(h.Values("Connection"), "upgrade"):
		return nil, errors.New("websocket: the reply's Connection isn't Upgrade")
	case h.Get("Sec-WebSocket-Accept") != AcceptKey(key):
		return nil, errors.New("websocket: the reply's Sec-WebSocket-Accept is wrong")
	}

	return newConn(conn, br, true, opts), nil
}

// HandshakeError is Dial's error for a server that answered the upgrade
// request with something other than 101: Status is its status line
// ("HTTP/1.1 403 Forbidden").
type HandshakeError struct {
	Status string
}

func (e *HandshakeError) Error() string {
	return "websocket: the server refused the upgrade: " + e.Status
}
