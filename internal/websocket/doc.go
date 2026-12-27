// Package websocket implements the WebSocket protocol, RFC 6455. The web
// terminal of govax uses it: a terminal emulator that runs in a browser
// exchanges keys and output with govax over a WebSocket.
//
// HTTP alone does not fit a terminal, because an HTTP server can send
// something only as the reply to a request. A WebSocket starts as an HTTP
// request that asks to "upgrade" the connection. After that, either end can
// send a message at any time over the same TCP connection.
//
// The Go standard library has no WebSocket, and govax avoids an outside
// module for one, so it has its own. The package is a leaf. It imports only
// the standard library, and does not import net/http, because internal/webline
// is the only package of govax that may contain an HTTP server
// (TestOnlyImporter there).
//
// There are two users. internal/webline is the server, and
// internal/browsertest is a client that controls Chrome in tests.
//
// # The opening handshake (section 4)
//
// The client sends an ordinary HTTP request with these headers:
//
//	GET /terminal HTTP/1.1
//	Upgrade: websocket
//	Connection: Upgrade
//	Sec-WebSocket-Version: 13
//	Sec-WebSocket-Key: <16 random bytes in base64>
//
// The server agrees with the status "101 Switching Protocols" and the header
// Sec-WebSocket-Accept. The value of that header is a hash of the key
// ([AcceptKey]). It proves that the server understood the request, and is not
// an ordinary HTTP server that returned something by accident. After the
// blank line that ends the reply, the connection carries frames.
//
// The server side has two functions, because the HTTP part belongs to the
// HTTP server of the caller:
//
//   - [CheckUpgrade] examines the method and the headers of the request. The
//     caller can still send an HTTP error at that point.
//   - [Upgrade] writes the 101 reply on a connection that the caller has
//     taken over from its HTTP server ("hijacked"), and returns a [Conn].
//
// [Dial] performs the handshake of a client on an open connection. A server
// that does not agree produces a [HandshakeError].
//
// This package does not check the Origin header, which names the web site
// that a page came from. The caller must do so, because a browser lets a page
// of any site open a WebSocket to any host. internal/webline checks it.
//
// # Frames (section 5)
//
// A message is sent as one or more frames. Each frame begins with two bytes:
//
//	bit 7 of byte 0     FIN: this is the last frame of the message
//	bits 6-4 of byte 0  RSV1-3: for extensions, always 0 here
//	bits 3-0 of byte 0  the opcode: 0 continuation, 1 text, 2 binary,
//	                    8 close, 9 ping, 10 pong
//	bit 7 of byte 1     MASK: the payload is masked
//	bits 6-0 of byte 1  the length of the payload: 0 to 125, or 126 (the
//	                    length follows in 2 bytes), or 127 (in 8 bytes)
//
// The 4-byte masking key follows if MASK is set, and then the payload. A
// client must mask its frames: it combines byte i of the payload with
// key[i%4] by exclusive OR. A malicious web page therefore cannot choose the
// bytes on the wire, and cannot make them look like another protocol to a
// proxy on the way (section 10.3). A server does not mask its frames.
//
// Close, ping, and pong are control frames. They carry at most 125 bytes, are
// never split, and can arrive between the frames of a message.
//
// [Conn.ReadMessage] joins the frames of a message, answers each ping with a
// pong, and passes each pong to Options.OnPong. [Conn.WriteMessage] always
// sends a message as one frame. Extensions, such as compression, and
// subprotocols are not supported.
//
// # Closing and errors (sections 5.5.1 and 7)
//
// Either end can send a close frame with a status code, such as 1000 for a
// normal close, and a reason. The other end answers with a close frame, and
// the server then closes the TCP connection.
//
// If the other end breaks the protocol, ReadMessage sends the code that the
// RFC assigns to the fault and closes the connection. The codes are 1002 for
// a malformed frame, 1007 for text that is not valid UTF-8, and 1009 for a
// message longer than Options.MaxMessage. ReadMessage then returns a
// [CloseError] with Local set. A CloseError without Local is a close that the
// other end began.
//
// # Maintenance rules
//
//   - Only one goroutine may call ReadMessage. Any goroutine may write, and a
//     mutex keeps the bytes of each frame together.
//   - After a close frame has been sent, every write returns [ErrClosed].
//   - The bytes that arrive come from an untrusted network. Check a length
//     against its limit before memory is allocated for it.
//
// # Testing and further reading
//
// TestRFCExamples uses the example frames of the RFC, TestMalformed sends
// each kind of fault, and FuzzReadMessage reads random bytes. The reasons for
// writing the package are in Decision 2 of docs/planning/PHASE-179 - web
// terminal plan and server.md.
package websocket
