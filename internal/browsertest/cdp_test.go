package browsertest

import (
	"bufio"
	"encoding/json"
	"errors"
	"net"
	"net/textproto"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tucats/govax/internal/forksafe"
	"github.com/tucats/govax/internal/websocket"
)

// fakeCDP is a DevTools server for CDP's tests: it accepts one
// WebSocket, and hands each command it receives to the test's serve
// function, which answers through the server's methods as it likes (out
// of order, late, never, or with events between).
type fakeCDP struct {
	t    *testing.T
	l    net.Listener
	path string

	mu   sync.Mutex
	ws   *websocket.Conn
	seen []string // the requests' paths and Origin headers
}

// fakeCommand is a command as the fake server received it.
type fakeCommand struct {
	ID        int64           `json:"id"`
	Method    string          `json:"method"`
	Params    json.RawMessage `json:"params"`
	SessionID string          `json:"sessionId"`
}

// newFakeCDP starts a fake server on the loopback; serve is called with
// each command, on the server's goroutine.
func newFakeCDP(t *testing.T, serve func(f *fakeCDP, cmd fakeCommand)) *fakeCDP {
	t.Helper()

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	// The browser tests beside these start Chrome, which mustn't inherit
	// a connection accepted here: TestCDPLost waits for one to close.
	l = forksafe.Listener(l)

	f := &fakeCDP{t: t, l: l, path: "/devtools/browser/fake"}

	t.Cleanup(func() {
		_ = l.Close()

		f.mu.Lock()
		if f.ws != nil {
			_ = f.ws.Close()
		}
		f.mu.Unlock()
	})

	go f.accept(serve)

	return f
}

func (f *fakeCDP) accept(serve func(f *fakeCDP, cmd fakeCommand)) {
	conn, err := f.l.Accept()
	if err != nil {
		return
	}

	br := bufio.NewReader(conn)
	tp := textproto.NewReader(br)

	line, err := tp.ReadLine()
	if err != nil {
		return
	}

	h, err := tp.ReadMIMEHeader()
	if err != nil {
		return
	}

	fields := strings.Fields(line)

	key, err := websocket.CheckUpgrade(fields[0], h)
	if err != nil {
		_, _ = conn.Write([]byte("HTTP/1.1 400 Bad Request\r\n\r\n"))
		_ = conn.Close()

		return
	}

	ws, err := websocket.Upgrade(conn, br, key, websocket.Options{})
	if err != nil {
		return
	}

	f.mu.Lock()
	f.ws = ws
	f.seen = append(f.seen, fields[1], "Origin="+h.Get("Origin"))
	f.mu.Unlock()

	for {
		_, data, err := ws.ReadMessage()
		if err != nil {
			return
		}

		var cmd fakeCommand
		if err := json.Unmarshal(data, &cmd); err != nil {
			f.t.Errorf("the fake server received %q: %v", data, err)

			return
		}

		serve(f, cmd)
	}
}

// send sends one message, given as JSON text.
func (f *fakeCDP) send(text string) {
	f.mu.Lock()
	ws := f.ws
	f.mu.Unlock()

	_ = ws.WriteMessage(websocket.TextMessage, []byte(text))
}

// reply answers a command with a result, given as JSON text.
func (f *fakeCDP) reply(cmd fakeCommand, result string) {
	m := map[string]any{"id": cmd.ID, "result": json.RawMessage(result)}
	if cmd.SessionID != "" {
		m["sessionId"] = cmd.SessionID
	}

	data, _ := json.Marshal(m)
	f.send(string(data))
}

// drop closes the connection, as a browser that crashed would.
func (f *fakeCDP) drop() {
	f.mu.Lock()
	ws := f.ws
	f.mu.Unlock()

	_ = ws.Close()
}

func (f *fakeCDP) dial(t *testing.T) *CDP {
	t.Helper()

	c, err := DialCDP(f.l.Addr().String(), f.path)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = c.Close() })

	return c
}

// TestCDPCall: a command goes out with an id, its method, its params,
// and its session; the answer's result comes back decoded; the request
// had the browser's path and no Origin.
func TestCDPCall(t *testing.T) {
	t.Parallel()

	got := make(chan fakeCommand, 1)
	f := newFakeCDP(t, func(f *fakeCDP, cmd fakeCommand) {
		got <- cmd

		f.reply(cmd, `{"frameId":"F1","loaderId":"L1"}`)
	})

	c := f.dial(t)

	var result struct{ FrameID string }
	if err := c.Call("S1", "Page.navigate", map[string]string{"url": "http://example/"}, &result); err != nil {
		t.Fatal(err)
	}

	if result.FrameID != "F1" {
		t.Errorf("the result: %+v", result)
	}

	cmd := <-got
	if cmd.ID == 0 || cmd.Method != "Page.navigate" || cmd.SessionID != "S1" || string(cmd.Params) != `{"url":"http://example/"}` {
		t.Errorf("the command: %+v, params %s", cmd, cmd.Params)
	}

	f.mu.Lock()
	seen := strings.Join(f.seen, " ")
	f.mu.Unlock()

	if seen != "/devtools/browser/fake Origin=" {
		t.Errorf("the request: %s", seen)
	}

	// A browser's command has no session and, with no params, none sent.
	if err := c.Call("", "Browser.close", nil, nil); err != nil {
		t.Fatal(err)
	}

	cmd = <-got
	if cmd.SessionID != "" || cmd.Params != nil {
		t.Errorf("the browser's command: %+v, params %s", cmd, cmd.Params)
	}
}

// TestCDPOutOfOrder: answers that come in another order than the
// commands each reach their own call.
func TestCDPOutOfOrder(t *testing.T) {
	t.Parallel()

	var mu sync.Mutex

	var held []fakeCommand

	f := newFakeCDP(t, func(f *fakeCDP, cmd fakeCommand) {
		mu.Lock()
		defer mu.Unlock()

		held = append(held, cmd)
		if len(held) < 3 {
			return
		}

		// All three in: answer them last first, each with its method.
		for i := len(held) - 1; i >= 0; i-- {
			f.reply(held[i], `{"method":"`+held[i].Method+`"}`)
		}
	})

	c := f.dial(t)

	var wg sync.WaitGroup

	for _, m := range []string{"A.one", "B.two", "C.three"} {
		wg.Go(func() {
			var r struct{ Method string }
			if err := c.Call("", m, nil, &r); err != nil {
				t.Error(err)
			} else if r.Method != m {
				t.Errorf("%s's answer was %s's", m, r.Method)
			}
		})
	}

	wg.Wait()
}

// TestCDPError: a refusal is a *CDPError naming the method, the code,
// the message, and the data.
func TestCDPError(t *testing.T) {
	t.Parallel()

	f := newFakeCDP(t, func(f *fakeCDP, cmd fakeCommand) {
		f.send(`{"id":` + jsonInt(cmd.ID) + `,"error":{"code":-32000,"message":"Cannot navigate to invalid URL","data":"x"}}`)
	})

	c := f.dial(t)

	err := c.Call("S", "Page.navigate", map[string]string{"url": "::"}, nil)

	var ce *CDPError
	if !errors.As(err, &ce) || ce.Method != "Page.navigate" || ce.Code != -32000 || ce.Message != "Cannot navigate to invalid URL" || ce.Data != "x" {
		t.Fatalf("the error: %#v", err)
	}

	if err.Error() != "Page.navigate: Cannot navigate to invalid URL (-32000): x" {
		t.Errorf("the error's text: %s", err)
	}
}

// TestCDPEvents: events between the answers reach their handlers, in
// order, with their sessions; an event with no handler is passed over;
// the answer still reaches its call.
func TestCDPEvents(t *testing.T) {
	t.Parallel()

	f := newFakeCDP(t, func(f *fakeCDP, cmd fakeCommand) {
		f.send(`{"method":"Page.loadEventFired","params":{"timestamp":1},"sessionId":"S1"}`)
		f.send(`{"method":"Nobody.listens","params":{}}`)
		f.send(`{"method":"Page.loadEventFired","params":{"timestamp":2}}`)
		f.reply(cmd, `{}`)
	})

	c := f.dial(t)

	var mu sync.Mutex

	var events []string

	c.On("Page.loadEventFired", func(session string, params json.RawMessage) {
		mu.Lock()
		defer mu.Unlock()

		events = append(events, session+":"+string(params))
	})

	if err := c.Call("S1", "Page.enable", nil, nil); err != nil {
		t.Fatal(err)
	}

	// The events came before the answer, and one goroutine reads both,
	// so the handlers have run.
	mu.Lock()
	defer mu.Unlock()

	if got := strings.Join(events, " "); got != `S1:{"timestamp":1} :{"timestamp":2}` {
		t.Errorf("the events: %s", got)
	}
}

// TestCDPTimeout: a command never answered fails after the timeout, and
// an answer that comes after is passed over; the connection goes on.
func TestCDPTimeout(t *testing.T) {
	t.Parallel()

	late := make(chan fakeCommand, 1)
	f := newFakeCDP(t, func(f *fakeCDP, cmd fakeCommand) {
		if cmd.Method == "Slow.thing" {
			late <- cmd

			return
		}

		f.reply(cmd, `{"ok":true}`)
	})

	c := f.dial(t)
	c.Timeout = 50 * time.Millisecond

	err := c.Call("", "Slow.thing", nil, nil)
	if err == nil || !strings.Contains(err.Error(), "Slow.thing: no answer in 50ms") {
		t.Fatalf("the error: %v", err)
	}

	f.reply(<-late, `{}`)

	var r struct{ OK bool }
	if err := c.Call("", "Quick.thing", nil, &r); err != nil || !r.OK {
		t.Errorf("the next call: %v, %+v", err, r)
	}
}

// TestCDPLost: a connection lost mid-call fails the call at once with
// ErrCDPClosed, as it does every later one; Done is closed.
func TestCDPLost(t *testing.T) {
	t.Parallel()

	f := newFakeCDP(t, func(f *fakeCDP, _ fakeCommand) { f.drop() })

	c := f.dial(t)

	start := time.Now()

	if err := c.Call("", "Any.thing", nil, nil); !errors.Is(err, ErrCDPClosed) {
		t.Fatalf("the call's error: %v", err)
	}

	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("the call took %s to fail", took)
	}

	select {
	case <-c.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("Done isn't closed")
	}

	if err := c.Call("", "Another.thing", nil, nil); !errors.Is(err, ErrCDPClosed) {
		t.Errorf("a later call's error: %v", err)
	}
}

// TestCDPClose: Close ends the connection; a call after fails.
func TestCDPClose(t *testing.T) {
	t.Parallel()

	f := newFakeCDP(t, func(f *fakeCDP, cmd fakeCommand) { f.reply(cmd, `{}`) })

	c := f.dial(t)

	if err := c.Call("", "A.b", nil, nil); err != nil {
		t.Fatal(err)
	}

	_ = c.Close()

	if err := c.Call("", "A.b", nil, nil); !errors.Is(err, ErrCDPClosed) {
		t.Errorf("a call after Close: %v", err)
	}
}

func jsonInt(n int64) string {
	data, _ := json.Marshal(n)

	return string(data)
}
