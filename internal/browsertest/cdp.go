package browsertest

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/tucats/govax/internal/websocket"
)

// The Chrome DevTools Protocol (CDP) is how a program drives Chrome: JSON
// messages over a WebSocket. The program sends a command,
//
//	{"id": 7, "method": "Page.navigate", "params": {"url": "..."}, "sessionId": "..."}
//
// and Chrome answers it, in time, with a message carrying the same id and
// either a result or an error:
//
//	{"id": 7, "result": {"frameId": "..."}, "sessionId": "..."}
//	{"id": 7, "error": {"code": -32000, "message": "Cannot navigate to invalid URL"}}
//
// Between the answers come events, which have a method and no id:
//
//	{"method": "Page.loadEventFired", "params": {"timestamp": 1.5}, "sessionId": "..."}
//
// The browser itself is one target of the protocol and each page another.
// One WebSocket, the browser's, carries every target's messages: a page's
// commands and events carry the session id that attaching to the page
// gave (Target.attachToTarget with flatten), and the browser's carry
// none. A CDP here is that one WebSocket.

// DefaultCallTimeout is how long Call waits for an answer, unless
// CDP.Timeout says otherwise.
const DefaultCallTimeout = 30 * time.Second

// maxCDPMessage is the largest message the connection takes: a
// screenshot arrives as base64 in one message, several megabytes for a
// large window.
const maxCDPMessage = 64 << 20

// ErrCDPClosed is a call's error once the connection has ended: Close was
// called, or the browser went away.
var ErrCDPClosed = errors.New("browsertest: the DevTools connection is closed")

// CDPError is a command the browser refused: the error object of its
// answer, and the command's method.
type CDPError struct {
	Method  string
	Code    int
	Message string
	Data    string
}

func (e *CDPError) Error() string {
	if e.Data != "" {
		return fmt.Sprintf("%s: %s (%d): %s", e.Method, e.Message, e.Code, e.Data)
	}

	return fmt.Sprintf("%s: %s (%d)", e.Method, e.Message, e.Code)
}

// EventHandler is told of an event: the session it came from ("" for the
// browser's own) and its params, as JSON to decode.
type EventHandler func(session string, params json.RawMessage)

// CDP is a connection to a browser's DevTools protocol. Any goroutine may
// call Call; events go to the handlers On registered, on the goroutine
// that reads the connection.
type CDP struct {
	ws *websocket.Conn

	// Timeout is how long Call waits for an answer: DefaultCallTimeout
	// if 0. Set it before the first call.
	Timeout time.Duration

	// mu guards everything below.
	mu       sync.Mutex
	nextID   int64
	pending  map[int64]chan answer
	handlers map[string][]EventHandler
	err      error // why the connection ended, once it has

	// done is closed when the connection has ended.
	done chan struct{}
}

// answer is what the reader hands a waiting call: the result, or the
// error that ended it.
type answer struct {
	result json.RawMessage
	err    error
}

// message is any message from the browser: an answer has an ID, an event
// a Method.
type message struct {
	ID        int64           `json:"id"`
	Method    string          `json:"method"`
	Params    json.RawMessage `json:"params"`
	Result    json.RawMessage `json:"result"`
	SessionID string          `json:"sessionId"`
	Error     *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    string `json:"data"`
	} `json:"error"`
}

// command is a message to the browser.
type command struct {
	ID        int64  `json:"id"`
	Method    string `json:"method"`
	Params    any    `json:"params,omitempty"`
	SessionID string `json:"sessionId,omitempty"`
}

// DialCDP connects to a browser's DevTools WebSocket at address (host and
// port) and path (DevToolsActivePort's second line,
// "/devtools/browser/..."). The request has no Origin: Chrome refuses a
// WebSocket from a web page's origin it wasn't told to allow, and this
// isn't one.
func DialCDP(address, path string) (*CDP, error) {
	tcp, err := net.DialTimeout("tcp", address, 10*time.Second)
	if err != nil {
		return nil, err
	}

	ws, err := websocket.Dial(tcp, websocket.DialOptions{Host: address, Path: path}, websocket.Options{MaxMessage: maxCDPMessage})
	if err != nil {
		_ = tcp.Close()

		return nil, err
	}

	return NewCDP(ws), nil
}

// NewCDP makes a CDP of a WebSocket already connected to a DevTools
// server, and starts reading it.
func NewCDP(ws *websocket.Conn) *CDP {
	c := &CDP{
		ws:       ws,
		pending:  map[int64]chan answer{},
		handlers: map[string][]EventHandler{},
		done:     make(chan struct{}),
	}

	go c.read()

	return c
}

// On registers h for the events named method ("Runtime.exceptionThrown").
// Handlers run on the goroutine reading the connection, one event at a
// time, in the order the events came: a handler must be quick, and must
// not call Call, whose answer that goroutine would have to read.
func (c *CDP) On(method string, h EventHandler) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.handlers[method] = append(c.handlers[method], h)
}

// Call sends a command and waits for its answer. session is the target's
// session id, "" for the browser's own commands; params is marshalled to
// JSON (nil for none); the answer's result is unmarshalled into result
// (nil to ignore it). The browser's refusal is a *CDPError.
func (c *CDP) Call(session, method string, params, result any) error {
	return c.CallTimeout(session, method, params, result, 0)
}

// CallTimeout is Call with a timeout of its own (0 for c.Timeout's).
func (c *CDP) CallTimeout(session, method string, params, result any, timeout time.Duration) error {
	ch := make(chan answer, 1)

	c.mu.Lock()

	if c.err != nil {
		err := c.err
		c.mu.Unlock()

		return fmt.Errorf("%s: %w", method, err)
	}

	c.nextID++
	id := c.nextID
	c.pending[id] = ch
	c.mu.Unlock()

	data, err := json.Marshal(command{ID: id, Method: method, Params: params, SessionID: session})
	if err == nil {
		err = c.ws.WriteMessage(websocket.TextMessage, data)
	}

	if err != nil {
		c.forget(id)

		return fmt.Errorf("%s: %w", method, err)
	}

	if timeout <= 0 {
		timeout = c.Timeout
	}

	if timeout <= 0 {
		timeout = DefaultCallTimeout
	}

	timer := time.NewTimer(timeout)
	defer timer.Stop()

	select {
	case a := <-ch:
		if a.err != nil {
			if ce, ok := errors.AsType[*CDPError](a.err); ok {
				ce.Method = method

				return ce
			}

			return fmt.Errorf("%s: %w", method, a.err)
		}

		if result != nil && len(a.result) > 0 {
			if err := json.Unmarshal(a.result, result); err != nil {
				return fmt.Errorf("%s: the answer: %w", method, err)
			}
		}

		return nil

	case <-timer.C:
		c.forget(id)

		return fmt.Errorf("%s: no answer in %s", method, timeout)
	}
}

// forget drops a call's channel: it has stopped waiting.
func (c *CDP) forget(id int64) {
	c.mu.Lock()
	delete(c.pending, id)
	c.mu.Unlock()
}

// Done is closed when the connection has ended.
func (c *CDP) Done() <-chan struct{} { return c.done }

// Close ends the connection: calls waiting, and later ones, fail with
// ErrCDPClosed.
func (c *CDP) Close() error {
	err := c.ws.Close()
	<-c.done

	return err
}

// read reads the browser's messages until the connection ends, handing
// each answer to its call and each event to its handlers.
func (c *CDP) read() {
	for {
		kind, data, err := c.ws.ReadMessage()
		if err != nil {
			c.end(err)

			return
		}

		if kind != websocket.TextMessage {
			continue
		}

		var m message
		if json.Unmarshal(data, &m) != nil {
			continue
		}

		if m.ID != 0 {
			c.answer(m)

			continue
		}

		c.mu.Lock()
		hs := c.handlers[m.Method]
		c.mu.Unlock()

		for _, h := range hs {
			h(m.SessionID, m.Params)
		}
	}
}

// answer gives an answer to the call waiting for it, if one still is.
func (c *CDP) answer(m message) {
	c.mu.Lock()
	ch, ok := c.pending[m.ID]
	delete(c.pending, m.ID)
	c.mu.Unlock()

	if !ok {
		return
	}

	if m.Error != nil {
		ch <- answer{err: &CDPError{Code: m.Error.Code, Message: m.Error.Message, Data: m.Error.Data}}

		return
	}

	ch <- answer{result: m.Result}
}

// end records that the connection has ended and fails every call still
// waiting.
func (c *CDP) end(why error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.err = fmt.Errorf("%w (%v)", ErrCDPClosed, why)

	for id, ch := range c.pending {
		ch <- answer{err: c.err}
		delete(c.pending, id)
	}

	close(c.done)

	_ = c.ws.Close()
}
