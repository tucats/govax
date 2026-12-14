// Package websocket is govax's own implementation of the WebSocket
// protocol, RFC 6455 (docs/planning/PHASE-179 - web terminal plan and
// server.md, Decision 2), for the web terminal: a browser's VT100
// emulator talks to govax over one.
//
// The Go standard library has an HTTP server but no WebSocket, and the
// project takes no outside module for it. The protocol is small: a
// connection starts as an HTTP request that asks to "upgrade", and from
// then on both ends send each other messages, each a series of frames.
// This package is a leaf: it imports only the standard library, and not
// net/http, so that the HTTP server stays in internal/webline alone.
//
// # The opening handshake (RFC 6455, section 4)
//
// A browser asks for a WebSocket with an ordinary HTTP GET carrying
// these headers:
//
//	Upgrade: websocket
//	Connection: Upgrade
//	Sec-WebSocket-Version: 13
//	Sec-WebSocket-Key: <16 random bytes in base64>
//
// The server agrees by answering "101 Switching Protocols" with
// Sec-WebSocket-Accept, a hash of the key (AcceptKey), which proves the
// server understood the request as a WebSocket one. After the blank
// line that ends that reply, the TCP connection carries frames.
//
// The server side is split in two, because the HTTP part belongs to the
// caller's HTTP server: CheckUpgrade looks at the request's method and
// headers (before the caller takes the connection over from its HTTP
// server, "hijacking" it), and Upgrade writes the 101 reply on the
// taken connection and returns a Conn. Dial is the client side, used by
// govax's tests and its browser harness.
//
// # Frames (section 5)
//
// Each frame begins with two bytes:
//
//	bit 7 of byte 0     FIN: this is the message's last frame
//	bits 6-4 of byte 0  RSV1-3: for extensions; this package has none, so 0
//	bits 3-0 of byte 0  the opcode: 0 continuation, 1 text, 2 binary,
//	                    8 close, 9 ping, 10 pong
//	bit 7 of byte 1     MASK: the payload is masked (a client's must be)
//	bits 6-0 of byte 1  the payload's length: 0 to 125, or 126 (the
//	                    length follows in 2 bytes), or 127 (in 8 bytes)
//
// then the 4-byte masking key, if MASK is set, and the payload. A client
// XORs its payload with the key, byte i with key[i%4], so that a frame's
// bytes can't be chosen by a web page to look like some other protocol
// to a proxy in between (section 10.3). A server's frames are not
// masked.
//
// A message is a text or binary frame followed by continuation frames
// until one has FIN set. Control frames (close, ping, pong) are never
// fragmented, carry at most 125 bytes, and may come between a message's
// frames. Conn.ReadMessage puts a message's frames together, answers a
// ping with a pong itself, and reports a pong to Options.OnPong.
//
// # Closing (sections 5.5.1 and 7)
//
// Either end may send a close frame, with a 2-byte status code (1000 for
// a normal close, 1002 for a protocol error, ...) and a reason. The other
// end answers with a close frame of its own, and then the server closes
// the TCP connection. A Conn that receives a frame breaking the rules
// sends the close code the RFC names for it (1002, 1007, 1009) and
// reports a CloseError.
package websocket
