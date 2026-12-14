package websocket

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/textproto"
	"strings"
	"testing"
	"time"
)

// fakeConn is a net.Conn whose reads come from in and whose writes go to
// out, for reading frames written by hand.
type fakeConn struct {
	in     io.Reader
	out    bytes.Buffer
	closed bool
}

func (f *fakeConn) Read(p []byte) (int, error)       { return f.in.Read(p) }
func (f *fakeConn) Write(p []byte) (int, error)      { return f.out.Write(p) }
func (f *fakeConn) Close() error                     { f.closed = true; return nil }
func (f *fakeConn) LocalAddr() net.Addr              { return &net.TCPAddr{} }
func (f *fakeConn) RemoteAddr() net.Addr             { return &net.TCPAddr{} }
func (f *fakeConn) SetDeadline(time.Time) error      { return nil }
func (f *fakeConn) SetReadDeadline(time.Time) error  { return nil }
func (f *fakeConn) SetWriteDeadline(time.Time) error { return nil }

// reading returns a Conn reading data, as a server (client false) or a
// client, and the fake under it.
func reading(data []byte, client bool, opts Options) (*Conn, *fakeConn) {
	f := &fakeConn{in: bytes.NewReader(data)}

	return newConn(f, bufio.NewReader(f), client, opts), f
}

// TestAcceptKey is RFC 6455's example (section 1.3).
func TestAcceptKey(t *testing.T) {
	t.Parallel()

	if got, want := AcceptKey("dGhlIHNhbXBsZSBub25jZQ=="), "s3pPLMBiTxaQ9kYGzzhZRbK+xOo="; got != want {
		t.Errorf("AcceptKey = %q, want %q", got, want)
	}
}

// TestRFCExamples reads section 5.7's frames.
func TestRFCExamples(t *testing.T) {
	t.Parallel()

	hello := []byte("Hello")
	long := bytes.Repeat([]byte{'x'}, 256)
	huge := bytes.Repeat([]byte{'y'}, 65536)

	cases := []struct {
		name   string
		client bool // read as a client: the frames are a server's
		data   []byte
		kind   MessageType
		want   []byte
	}{
		{"unmasked text", true, []byte{0x81, 0x05, 'H', 'e', 'l', 'l', 'o'}, TextMessage, hello},
		{"masked text", false, []byte{0x81, 0x85, 0x37, 0xfa, 0x21, 0x3d, 0x7f, 0x9f, 0x4d, 0x51, 0x58}, TextMessage, hello},
		{"fragmented", true, []byte{0x01, 0x03, 'H', 'e', 'l', 0x80, 0x02, 'l', 'o'}, TextMessage, hello},
		{"256 bytes", true, append([]byte{0x82, 0x7E, 0x01, 0x00}, long...), BinaryMessage, long},
		{"64 KiB", true, append([]byte{0x82, 0x7F, 0, 0, 0, 0, 0, 1, 0, 0}, huge...), BinaryMessage, huge},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			c, _ := reading(tc.data, tc.client, Options{})

			kind, got, err := c.ReadMessage()
			if err != nil {
				t.Fatal(err)
			}

			if kind != tc.kind || !bytes.Equal(got, tc.want) {
				t.Errorf("got %d %q..., want %d %q...", kind, trim(got), tc.kind, trim(tc.want))
			}
		})
	}
}

func trim(b []byte) []byte {
	if len(b) > 10 {
		return b[:10]
	}

	return b
}

// masked is a client's frame: fin, opcode, and payload, masked with a
// fixed key.
func masked(fin bool, opcode byte, payload []byte) []byte {
	b0 := opcode
	if fin {
		b0 |= 0x80
	}

	key := [4]byte{1, 2, 3, 4}
	out := []byte{b0}

	switch n := len(payload); {
	case n <= 125:
		out = append(out, 0x80|byte(n))
	case n <= 0xFFFF:
		out = append(out, 0x80|126)
		out = binary.BigEndian.AppendUint16(out, uint16(n))
	default:
		out = append(out, 0x80|127)
		out = binary.BigEndian.AppendUint64(out, uint64(n))
	}

	out = append(out, key[:]...)
	start := len(out)
	out = append(out, payload...)
	mask(out[start:], key)

	return out
}

// closeCodeWritten is the code of the close frame at the end of out, a
// server's (unmasked) frames, or -1.
func closeCodeWritten(out []byte) int {
	for len(out) >= 2 {
		n := int(out[1] & 0x7F)
		if n > 125 || len(out) < 2+n {
			return -1
		}

		if out[0]&0x0F == opClose && n >= 2 {
			return int(binary.BigEndian.Uint16(out[2:]))
		}

		out = out[2+n:]
	}

	return -1
}

// TestMalformed reads frames that break the protocol, each as a server,
// and checks the close code sent and returned.
func TestMalformed(t *testing.T) {
	t.Parallel()

	cat := func(frames ...[]byte) []byte { return bytes.Join(frames, nil) }

	cases := []struct {
		name string
		data []byte
		code int
	}{
		{"reserved bit", []byte{0xC1, 0x80, 1, 2, 3, 4}, CloseProtocolError},
		{"reserved data opcode", masked(true, 0x3, nil), CloseProtocolError},
		{"reserved control opcode", masked(true, 0xB, nil), CloseProtocolError},
		{"fragmented ping", masked(false, opPing, nil), CloseProtocolError},
		{"long ping", masked(true, opPing, make([]byte, 126)), CloseProtocolError},
		{"unmasked from a client", []byte{0x81, 0x01, 'a'}, CloseProtocolError},
		{"continuation first", masked(true, opContinuation, []byte("a")), CloseProtocolError},
		{"message within a message", cat(masked(false, opText, []byte("a")), masked(true, opText, []byte("b"))), CloseProtocolError},
		{"too big", masked(true, opBinary, make([]byte, 101)), CloseTooBig},
		{"too big across frames", cat(masked(false, opBinary, make([]byte, 60)), masked(true, opContinuation, make([]byte, 60))), CloseTooBig},
		{"text not UTF-8", masked(true, opText, []byte{0xff, 0xfe}), CloseInvalidData},
		{"fragmented text not UTF-8", cat(masked(false, opText, []byte{0xe2, 0x82}), masked(true, opContinuation, []byte{0x41})), CloseInvalidData},
		{"close with 1 byte", masked(true, opClose, []byte{3}), CloseProtocolError},
		{"close code 1005", masked(true, opClose, []byte{0x03, 0xED}), CloseProtocolError},
		{"close code 999", masked(true, opClose, []byte{0x03, 0xE7}), CloseProtocolError},
		{"close code 2000", masked(true, opClose, []byte{0x07, 0xD0}), CloseProtocolError},
		{"close reason not UTF-8", masked(true, opClose, []byte{0x03, 0xE8, 0xff}), CloseInvalidData},
		{"64-bit length's top bit", []byte{0x82, 0xFF, 0x80, 0, 0, 0, 0, 0, 0, 1}, CloseProtocolError},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			c, f := reading(tc.data, false, Options{MaxMessage: 100})

			_, _, err := c.ReadMessage()

			var ce *CloseError
			if !errors.As(err, &ce) || !ce.Local || ce.Code != tc.code {
				t.Fatalf("err = %v, want a local close %d", err, tc.code)
			}

			if got := closeCodeWritten(f.out.Bytes()); got != tc.code {
				t.Errorf("close frame sent with %d, want %d", got, tc.code)
			}

			if !f.closed {
				t.Error("the connection wasn't closed")
			}
		})
	}
}

// TestControlFrames: a ping between a message's fragments is answered at
// once, a pong goes to OnPong, and the message comes whole.
func TestControlFrames(t *testing.T) {
	t.Parallel()

	data := bytes.Join([][]byte{
		masked(false, opText, []byte("Hel")),
		masked(true, opPing, []byte("are you there")),
		masked(true, opPong, []byte("yes")),
		masked(true, opContinuation, []byte("lo")),
	}, nil)

	var pongs []string

	c, f := reading(data, false, Options{OnPong: func(p []byte) { pongs = append(pongs, string(p)) }})

	kind, msg, err := c.ReadMessage()
	if err != nil {
		t.Fatal(err)
	}

	if kind != TextMessage || string(msg) != "Hello" {
		t.Errorf("message = %d %q", kind, msg)
	}

	want := append([]byte{0x8A, 13}, "are you there"...)
	if !bytes.Equal(f.out.Bytes(), want) {
		t.Errorf("pong sent = % x, want % x", f.out.Bytes(), want)
	}

	if len(pongs) != 1 || pongs[0] != "yes" {
		t.Errorf("pongs = %q", pongs)
	}
}

// TestCloseReceived: the other end's close is echoed with its code, a
// server closes the connection, and later writes fail.
func TestCloseReceived(t *testing.T) {
	t.Parallel()

	c, f := reading(masked(true, opClose, append([]byte{0x03, 0xE9}, "bye"...)), false, Options{})

	_, _, err := c.ReadMessage()

	var ce *CloseError
	if !errors.As(err, &ce) || ce.Local || ce.Code != CloseGoingAway || ce.Reason != "bye" {
		t.Fatalf("err = %#v", err)
	}

	if got := closeCodeWritten(f.out.Bytes()); got != CloseGoingAway {
		t.Errorf("echo's code = %d, want 1001", got)
	}

	if !f.closed {
		t.Error("the server didn't close the connection")
	}

	if err := c.WriteMessage(TextMessage, []byte("x")); !errors.Is(err, ErrClosed) {
		t.Errorf("write after close = %v, want ErrClosed", err)
	}
}

// TestCloseNoCode: a close frame with no code is echoed as a normal
// close and reported as 1005.
func TestCloseNoCode(t *testing.T) {
	t.Parallel()

	c, f := reading(masked(true, opClose, nil), false, Options{})

	_, _, err := c.ReadMessage()

	var ce *CloseError
	if !errors.As(err, &ce) || ce.Code != CloseNoStatus {
		t.Fatalf("err = %v", err)
	}

	if got := closeCodeWritten(f.out.Bytes()); got != CloseNormal {
		t.Errorf("echo's code = %d, want 1000", got)
	}
}

// header is a textproto.MIMEHeader for CheckUpgrade's tests.
func header(lines ...string) textproto.MIMEHeader {
	h := textproto.MIMEHeader{}

	for _, l := range lines {
		name, value, _ := strings.Cut(l, ":")
		h.Add(strings.TrimSpace(name), strings.TrimSpace(value))
	}

	return h
}

func TestCheckUpgrade(t *testing.T) {
	t.Parallel()

	good := []string{"Upgrade: websocket", "Connection: keep-alive, Upgrade", "Sec-WebSocket-Version: 13", "Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ=="}
	without := func(prefix string, extra ...string) []string {
		var out []string

		for _, l := range good {
			if !strings.HasPrefix(l, prefix) {
				out = append(out, l)
			}
		}

		return append(out, extra...)
	}

	cases := []struct {
		name   string
		method string
		lines  []string
		ok     bool
	}{
		{"good", "GET", good, true},
		{"Upgrade in capitals", "GET", without("Upgrade", "Upgrade: WebSocket"), true},
		{"POST", "POST", good, false},
		{"no Upgrade", "GET", without("Upgrade"), false},
		{"no Connection upgrade", "GET", without("Connection", "Connection: keep-alive"), false},
		{"version 8", "GET", without("Sec-WebSocket-Version", "Sec-WebSocket-Version: 8"), false},
		{"short key", "GET", without("Sec-WebSocket-Key", "Sec-WebSocket-Key: c2hvcnQ="), false},
		{"key not base64", "GET", without("Sec-WebSocket-Key", "Sec-WebSocket-Key: !!!!"), false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			key, err := CheckUpgrade(tc.method, header(tc.lines...))
			if ok := err == nil; ok != tc.ok {
				t.Fatalf("err = %v, want ok %v", err, tc.ok)
			}

			if tc.ok && key != "dGhlIHNhbXBsZSBub25jZQ==" {
				t.Errorf("key = %q", key)
			}
		})
	}

	if _, err := CheckUpgrade("GET", header(without("Sec-WebSocket-Version", "Sec-WebSocket-Version: 8")...)); !errors.Is(err, ErrVersion) {
		t.Errorf("version 8's error = %v, want ErrVersion", err)
	}
}

// serveOne accepts one connection on l, reads its request by hand (as an
// HTTP server would), and either upgrades it or replies with refuse.
func serveOne(t *testing.T, l net.Listener, refuse string) <-chan *Conn {
	t.Helper()

	done := make(chan *Conn, 1)

	go func() {
		conn, err := l.Accept()
		if err != nil {
			done <- nil

			return
		}

		br := bufio.NewReader(conn)
		tp := textproto.NewReader(br)

		line, _ := tp.ReadLine()
		h, _ := tp.ReadMIMEHeader()
		method, _, _ := strings.Cut(line, " ")

		if refuse != "" {
			_, _ = conn.Write([]byte("HTTP/1.1 " + refuse + "\r\nContent-Length: 0\r\n\r\n"))
			_ = conn.Close()
			done <- nil

			return
		}

		key, err := CheckUpgrade(method, h)
		if err != nil {
			t.Errorf("CheckUpgrade: %v", err)
			_ = conn.Close()
			done <- nil

			return
		}

		c, err := Upgrade(conn, br, key, Options{MaxMessage: 1 << 20})
		if err != nil {
			t.Errorf("Upgrade: %v", err)
		}

		done <- c
	}()

	return done
}

// TestRoundTrip: Dial and Upgrade over the loopback, messages both ways
// (one with a 64-bit length), and the closing handshake begun by the
// server.
func TestRoundTrip(t *testing.T) {
	t.Parallel()

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()

	served := serveOne(t, l, "")

	tcp, err := net.Dial("tcp", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer tcp.Close()

	client, err := Dial(tcp, DialOptions{Host: l.Addr().String(), Path: "/terminal", Origin: "http://" + l.Addr().String()}, Options{MaxMessage: 1 << 20})
	if err != nil {
		t.Fatal(err)
	}

	server := <-served
	if server == nil {
		t.Fatal("no server Conn")
	}

	big := bytes.Repeat([]byte("0123456789"), 7000)

	go func() {
		_ = client.WriteMessage(BinaryMessage, []byte("keys"))
		_ = client.WriteMessage(TextMessage, big)
	}()

	for _, want := range [][]byte{[]byte("keys"), big} {
		_, got, err := server.ReadMessage()
		if err != nil {
			t.Fatal(err)
		}

		if !bytes.Equal(got, want) {
			t.Fatalf("server read %d bytes, want %d", len(got), len(want))
		}
	}

	if err := server.WriteMessage(BinaryMessage, []byte("output")); err != nil {
		t.Fatal(err)
	}

	if _, got, err := client.ReadMessage(); err != nil || string(got) != "output" {
		t.Fatalf("client read %q, %v", got, err)
	}

	// The server closes; the client echoes; the server sees the echo and
	// closes the TCP connection; the client then reads its end.
	if err := server.WriteClose(CloseNormal, "logged out"); err != nil {
		t.Fatal(err)
	}

	var ce *CloseError
	if _, _, err := client.ReadMessage(); !errors.As(err, &ce) || ce.Code != CloseNormal || ce.Reason != "logged out" {
		t.Fatalf("client's close = %v", err)
	}

	if _, _, err := server.ReadMessage(); !errors.As(err, &ce) || ce.Code != CloseNormal {
		t.Fatalf("server's echo = %v", err)
	}

	_ = client.SetReadDeadline(time.Now().Add(5 * time.Second))

	if _, err := client.NetConn().Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
		t.Errorf("client's read after the close = %v, want EOF", err)
	}
}

// TestDialRefused: a reply other than 101 is a HandshakeError naming it.
func TestDialRefused(t *testing.T) {
	t.Parallel()

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()

	serveOne(t, l, "403 Forbidden")

	tcp, err := net.Dial("tcp", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer tcp.Close()

	_, err = Dial(tcp, DialOptions{Host: "x"}, Options{})

	var he *HandshakeError
	if !errors.As(err, &he) || !strings.Contains(he.Status, "403") {
		t.Errorf("err = %v, want a 403 HandshakeError", err)
	}
}

// FuzzReadMessage reads any bytes as a server: it must never panic, and
// must end with a message, a close, or the input's end.
func FuzzReadMessage(f *testing.F) {
	f.Add(masked(true, opText, []byte("Hello")))
	f.Add(bytes.Join([][]byte{masked(false, opBinary, []byte("a")), masked(true, opPing, nil), masked(true, opContinuation, []byte("b"))}, nil))
	f.Add(masked(true, opClose, []byte{0x03, 0xE8}))
	f.Add([]byte{0x82, 0xFF, 0x80, 0, 0, 0, 0, 0, 0, 1})

	f.Fuzz(func(t *testing.T, data []byte) {
		c, _ := reading(data, false, Options{MaxMessage: 4096})

		for range 8 {
			if _, _, err := c.ReadMessage(); err != nil {
				return
			}
		}
	})
}
