package websocket

import (
	"bufio"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"time"
	"unicode/utf8"
)

// MessageType is a data message's kind: text (UTF-8) or binary.
type MessageType int

// The data messages' types, which are their first frames' opcodes.
const (
	TextMessage   MessageType = 1
	BinaryMessage MessageType = 2
)

// The opcodes (RFC 6455, section 5.2).
const (
	opContinuation = 0x0
	opText         = 0x1
	opBinary       = 0x2
	opClose        = 0x8
	opPing         = 0x9
	opPong         = 0xA
)

// The close codes this package sends or names (section 7.4.1).
const (
	CloseNormal          = 1000 // the purpose is fulfilled
	CloseGoingAway       = 1001 // a server going down, a page left
	CloseProtocolError   = 1002 // a frame that breaks the rules
	CloseUnsupportedData = 1003 // a kind of data the endpoint can't take
	CloseNoStatus        = 1005 // never sent: a close frame with no code
	CloseInvalidData     = 1007 // text that isn't UTF-8
	ClosePolicyViolation = 1008 // a message against the endpoint's policy
	CloseTooBig          = 1009 // a message over the endpoint's limit
	CloseInternalError   = 1011 // the server met a condition it couldn't handle
)

// maxControlPayload is the most a control frame may carry (section 5.5).
const maxControlPayload = 125

// DefaultMaxMessage is Options.MaxMessage's default: 1 MiB.
const DefaultMaxMessage = 1 << 20

// Options are a Conn's settings.
type Options struct {
	// MaxMessage is the largest message, in bytes, the Conn accepts; a
	// larger one is refused with close code 1009. 0 for DefaultMaxMessage.
	MaxMessage int

	// OnPong, if not nil, is called with each pong's payload, on the
	// goroutine calling ReadMessage (a keep-alive's answer).
	OnPong func(payload []byte)
}

// ErrClosed is a write after the Conn has sent its close frame.
var ErrClosed = errors.New("websocket: the connection is closing")

// CloseError is ReadMessage's error when the connection has closed: the
// other end's close frame (Local false: Code is the code it sent,
// CloseNoStatus if none), or this end's own, sent because the other end
// broke the protocol (Local true: Code is the code sent, Reason what was
// wrong).
type CloseError struct {
	Code   int
	Reason string
	Local  bool
}

func (e *CloseError) Error() string {
	who := "the other end"
	if e.Local {
		who = "this end"
	}

	if e.Reason == "" {
		return fmt.Sprintf("websocket: closed by %s (%d)", who, e.Code)
	}

	return fmt.Sprintf("websocket: closed by %s (%d): %s", who, e.Code, e.Reason)
}

// Conn is a WebSocket connection. One goroutine at a time may call
// ReadMessage; any goroutine may write (WriteMessage, Ping, WriteClose),
// and the writes are kept whole.
type Conn struct {
	conn   net.Conn
	br     *bufio.Reader
	client bool
	opts   Options

	// wmu keeps each frame's bytes together; closeSent is under it.
	wmu       sync.Mutex
	closeSent bool

	// header is the reader's buffer for a frame's header.
	header [14]byte
}

func newConn(conn net.Conn, br *bufio.Reader, client bool, opts Options) *Conn {
	if opts.MaxMessage <= 0 {
		opts.MaxMessage = DefaultMaxMessage
	}

	return &Conn{conn: conn, br: br, client: client, opts: opts}
}

// NetConn is the TCP connection underneath, for its addresses.
func (c *Conn) NetConn() net.Conn { return c.conn }

// Close closes the TCP connection at once, with no closing handshake
// (WriteClose begins one).
func (c *Conn) Close() error { return c.conn.Close() }

// SetReadDeadline and SetWriteDeadline set the TCP connection's
// deadlines: a read or a write still waiting then fails.
func (c *Conn) SetReadDeadline(t time.Time) error  { return c.conn.SetReadDeadline(t) }
func (c *Conn) SetWriteDeadline(t time.Time) error { return c.conn.SetWriteDeadline(t) }

// frame is one frame as read: its FIN bit, its opcode, and its payload
// (unmasked).
type frame struct {
	fin     bool
	opcode  byte
	payload []byte
}

// ReadMessage returns the next data message, its frames put together.
// Control frames that come first are dealt with on the way: a ping is
// answered with a pong, a pong goes to Options.OnPong, and a close frame
// is answered with one (if this end hasn't sent its own) and returned as
// a *CloseError. A frame that breaks the protocol is answered with the
// close code for it, also returned as a *CloseError (Local true). A
// server closes the TCP connection once the close frames have crossed.
// Any other error is the connection's (a deadline, a reset).
func (c *Conn) ReadMessage() (MessageType, []byte, error) {
	var (
		kind    MessageType
		message []byte
		started bool
	)

	for {
		f, err := c.readFrame(len(message))
		if err != nil {
			return 0, nil, err
		}

		switch f.opcode {
		case opPing:
			if err := c.writeFrame(opPong, f.payload); err != nil && !errors.Is(err, ErrClosed) {
				return 0, nil, err
			}

		case opPong:
			if c.opts.OnPong != nil {
				c.opts.OnPong(f.payload)
			}

		case opClose:
			return 0, nil, c.closeReceivedFrame(f.payload)

		case opText, opBinary:
			if started {
				return 0, nil, c.fail(CloseProtocolError, "a new message began before the last one ended")
			}

			kind, message, started = MessageType(f.opcode), f.payload, true

		case opContinuation:
			if !started {
				return 0, nil, c.fail(CloseProtocolError, "a continuation frame with no message begun")
			}

			message = append(message, f.payload...)
		}

		// A control frame's FIN says nothing of the message it came
		// within: only a data frame's ends one.
		if started && f.fin && f.opcode&0x8 == 0 {
			if kind == TextMessage && !utf8.Valid(message) {
				return 0, nil, c.fail(CloseInvalidData, "a text message that isn't UTF-8")
			}

			if message == nil {
				message = []byte{}
			}

			return kind, message, nil
		}
	}
}

// readFrame reads one frame and checks its header: soFar is how much of
// a message has been read already, for the size limit.
func (c *Conn) readFrame(soFar int) (frame, error) {
	h := c.header[:2]
	if _, err := io.ReadFull(c.br, h); err != nil {
		return frame{}, err
	}

	f := frame{fin: h[0]&0x80 != 0, opcode: h[0] & 0x0F}
	masked := h[1]&0x80 != 0
	length := uint64(h[1] & 0x7F)

	if h[0]&0x70 != 0 {
		return frame{}, c.fail(CloseProtocolError, "a reserved bit is set")
	}

	control := f.opcode&0x8 != 0

	switch {
	case f.opcode > opBinary && f.opcode < opClose, f.opcode > opPong:
		return frame{}, c.fail(CloseProtocolError, fmt.Sprintf("opcode %#x is reserved", f.opcode))
	case control && !f.fin:
		return frame{}, c.fail(CloseProtocolError, "a control frame is fragmented")
	case control && length > maxControlPayload:
		return frame{}, c.fail(CloseProtocolError, "a control frame carries more than 125 bytes")
	case !c.client && !masked:
		return frame{}, c.fail(CloseProtocolError, "a client's frame isn't masked")
	case c.client && masked:
		return frame{}, c.fail(CloseProtocolError, "a server's frame is masked")
	}

	switch length {
	case 126:
		if _, err := io.ReadFull(c.br, c.header[:2]); err != nil {
			return frame{}, err
		}

		length = uint64(binary.BigEndian.Uint16(c.header[:2]))

	case 127:
		if _, err := io.ReadFull(c.br, c.header[:8]); err != nil {
			return frame{}, err
		}

		length = binary.BigEndian.Uint64(c.header[:8])
		if length>>63 != 0 {
			return frame{}, c.fail(CloseProtocolError, "a length with its top bit set")
		}
	}

	if !control && length > uint64(c.opts.MaxMessage-soFar) {
		return frame{}, c.fail(CloseTooBig, fmt.Sprintf("a message over %d bytes", c.opts.MaxMessage))
	}

	var key [4]byte

	if masked {
		if _, err := io.ReadFull(c.br, key[:]); err != nil {
			return frame{}, err
		}
	}

	f.payload = make([]byte, length)
	if _, err := io.ReadFull(c.br, f.payload); err != nil {
		return frame{}, err
	}

	if masked {
		mask(f.payload, key)
	}

	return f, nil
}

// mask XORs p with key, byte i with key[i%4]: masking and unmasking are
// the same operation.
func mask(p []byte, key [4]byte) {
	for i := range p {
		p[i] ^= key[i&3]
	}
}

// closeReceivedFrame deals with the other end's close frame: its code
// and reason checked, answered with a close frame unless this end sent
// one first, and the TCP connection closed by a server.
func (c *Conn) closeReceivedFrame(payload []byte) error {
	code, reason := CloseNoStatus, ""

	switch {
	case len(payload) == 1:
		return c.fail(CloseProtocolError, "a close frame with a 1-byte code")
	case len(payload) >= 2:
		code = int(binary.BigEndian.Uint16(payload))
		reason = string(payload[2:])

		if !validCloseCode(code) {
			return c.fail(CloseProtocolError, fmt.Sprintf("close code %d may not be sent", code))
		}

		if !utf8.ValidString(reason) {
			return c.fail(CloseInvalidData, "a close reason that isn't UTF-8")
		}
	}

	// The answer echoes the code, or is a normal close for a frame with
	// none (section 5.5.1).
	echo := code
	if echo == CloseNoStatus {
		echo = CloseNormal
	}

	_ = c.WriteClose(echo, "")

	if !c.client {
		_ = c.conn.Close()
	}

	return &CloseError{Code: code, Reason: reason}
}

// validCloseCode reports whether code may be sent in a close frame: the
// RFC's defined codes that an endpoint sends (1000 to 1003, 1007 to 1011),
// those IANA has registered since (1012 to 1014), and those for
// libraries and applications (3000 to 4999).
func validCloseCode(code int) bool {
	switch {
	case code >= 1000 && code <= 1003, code >= 1007 && code <= 1014:
		return true
	case code >= 3000 && code <= 4999:
		return true
	}

	return false
}

// fail answers a frame that broke the protocol: the close frame with
// code, the TCP connection closed (the other end can't be trusted to
// answer), and the error ReadMessage returns.
func (c *Conn) fail(code int, why string) error {
	_ = c.WriteClose(code, "")
	_ = c.conn.Close()

	return &CloseError{Code: code, Reason: why, Local: true}
}

// WriteMessage sends data as one message of kind, in one frame.
func (c *Conn) WriteMessage(kind MessageType, data []byte) error {
	if kind != TextMessage && kind != BinaryMessage {
		return fmt.Errorf("websocket: message type %d isn't text or binary", kind)
	}

	return c.writeFrame(byte(kind), data)
}

// Ping sends a ping with payload (at most 125 bytes); the other end's
// pong comes to Options.OnPong.
func (c *Conn) Ping(payload []byte) error {
	if len(payload) > maxControlPayload {
		return errors.New("websocket: a ping carries at most 125 bytes")
	}

	return c.writeFrame(opPing, payload)
}

// WriteClose begins the closing handshake (or answers the other end's):
// a close frame with code and reason, once; later writes fail with
// ErrClosed. The other end's answer comes to ReadMessage, as a
// *CloseError; the caller then closes the connection, or a server's
// ReadMessage already has.
func (c *Conn) WriteClose(code int, reason string) error {
	payload := make([]byte, 2, 2+len(reason))
	binary.BigEndian.PutUint16(payload, uint16(code))
	payload = append(payload, reason...)

	if len(payload) > maxControlPayload {
		payload = payload[:maxControlPayload]
	}

	c.wmu.Lock()
	defer c.wmu.Unlock()

	if c.closeSent {
		return ErrClosed
	}

	c.closeSent = true

	return c.writeLocked(opClose, payload)
}

// writeFrame sends one frame, FIN set, unless the close frame has gone.
func (c *Conn) writeFrame(opcode byte, payload []byte) error {
	c.wmu.Lock()
	defer c.wmu.Unlock()

	if c.closeSent {
		return ErrClosed
	}

	return c.writeLocked(opcode, payload)
}

// writeLocked writes one frame under wmu: the header, the masking key
// and masked payload from a client, the payload as it is from a server,
// in one write.
func (c *Conn) writeLocked(opcode byte, payload []byte) error {
	n := len(payload)
	buf := make([]byte, 0, 14+n)
	buf = append(buf, 0x80|opcode)

	var maskBit byte
	if c.client {
		maskBit = 0x80
	}

	switch {
	case n <= 125:
		buf = append(buf, maskBit|byte(n))
	case n <= 0xFFFF:
		buf = append(buf, maskBit|126)
		buf = binary.BigEndian.AppendUint16(buf, uint16(n))
	default:
		buf = append(buf, maskBit|127)
		buf = binary.BigEndian.AppendUint64(buf, uint64(n))
	}

	if c.client {
		var key [4]byte
		if _, err := rand.Read(key[:]); err != nil {
			return err
		}

		buf = append(buf, key[:]...)
		start := len(buf)
		buf = append(buf, payload...)
		mask(buf[start:], key)
	} else {
		buf = append(buf, payload...)
	}

	_, err := c.conn.Write(buf)

	return err
}
