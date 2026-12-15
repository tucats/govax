package browsertest

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	neturl "net/url"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"
)

// Safari is driven through W3C WebDriver: macOS's safaridriver is an HTTP
// server on a port of the driver's choosing, and each command is a
// request with a JSON body, its answer JSON with a "value":
//
//	POST /session                      {"capabilities": {...}}  a session: a window
//	POST /session/ID/url               {"url": "..."}           navigate; waits for the load
//	POST /session/ID/actions           {"actions": [...]}       key presses and releases
//	POST /session/ID/window/rect       {"width": w, ...}        the window's outside size
//	POST /session/ID/execute/sync      {"script": "...", ...}   run JavaScript (a promise awaited)
//	GET  /session/ID/screenshot                                 the window as base64 PNG
//	DELETE /session/ID                                          the window closed
//
// A key is a single character: a printable one types itself, and the
// keys that type none are characters of Unicode's private use area,
// U+E000 to U+E05D, that WebDriver gives them (U+E006 Return, U+E013 the
// up arrow, U+E01A to U+E023 the keypad's digits, ...).
//
// Safari needs two things done once by its user: `safaridriver
// --enable` (an administrator's password), and Develop ▸ Allow Remote
// Automation in Safari (Settings ▸ Advanced ▸ Show features for web
// developers shows the Develop menu). Safari must not be running when
// the tests start: one its user opened refuses the driver's sessions.
// Its window is always visible, and Safari allows one automation
// session at a time, so the harness runs Safari's tests one after
// another, across test processes too (lockSafari).
//
// WebDriver has no way to see a page's console, so Safari's Errors are
// those a script the driver puts in each page after it loads records:
// exceptions not caught, rejections not handled, and console.error's
// messages. An error while the page loads, or a resource that didn't
// load, isn't seen.

// webDriverKeys are WebDriver's characters for the keys that type none,
// by the key's code (keys.go's keyEvent.code). The function keys F13 to
// F20 have none, so Safari's driver can't press HELP, DO, and the rest.
var webDriverKeys = map[string]rune{
	"Enter":       '\uE006',
	"NumpadEnter": '\uE007',
	"Tab":         '\uE004',
	"Escape":      '\uE00C',
	"Backspace":   '\uE003',
	"Space":       '\uE00D',
	"ArrowLeft":   '\uE012',
	"ArrowUp":     '\uE013',
	"ArrowRight":  '\uE014',
	"ArrowDown":   '\uE015',
	"PageUp":      '\uE00E',
	"PageDown":    '\uE00F',
	"End":         '\uE010',
	"Home":        '\uE011',
	"Insert":      '\uE016',
	"Delete":      '\uE017',

	// The keypad. WebDriver has no NumLock: its Clear is the nearest, a
	// Mac's key in NumLock's place.
	"NumLock":        '\uE005',
	"NumpadEqual":    '\uE019',
	"NumpadMultiply": '\uE024',
	"NumpadAdd":      '\uE025',
	"NumpadSubtract": '\uE027',
	"NumpadDecimal":  '\uE028',
	"NumpadDivide":   '\uE029',
}

// The modifiers' characters.
const (
	webDriverShift   = '\uE008'
	webDriverControl = '\uE009'
)

func init() {
	for n := range 10 {
		webDriverKeys[fmt.Sprintf("Numpad%d", n)] = '\uE01A' + rune(n)
	}

	for n := 1; n <= 12; n++ {
		webDriverKeys[fmt.Sprintf("F%d", n)] = '\uE031' + rune(n-1)
	}
}

// webDriverKey is the character WebDriver presses for a key event.
//
// Safari gives WebDriver's keypad = (U+E019) to the page as the main
// keyboard's = (code Equal), which the page can't tell from typing =; so
// PF2, the keypad's =, is pressed as F2, which the page also takes as
// PF2 (keyboard.js).
//
// A shifted character on the digit row (! @ # $ % ^ & * ( )) is typed
// as its digit, Shift held around it (pressActions), as a person types
// it. Typed as itself with Shift held, Safari gives the page a dead key
// (key "Dead", code "Unidentified") and nothing is typed; without
// Shift, a key whose code is "Unidentified". With Ctrl held too
// (CTRL/@, CTRL/^) it is the other way about: Ctrl, Shift, and the
// character itself give the page the key, the digit nothing. The rest
// of the shifted characters (Z, ?, ~) come through as themselves.
func webDriverKey(k keyEvent) (rune, error) {
	if k.code == "NumpadEqual" {
		return webDriverKeys["F2"], nil
	}

	if r, ok := webDriverKeys[k.code]; ok {
		return r, nil
	}

	if digit, ok := strings.CutPrefix(k.code, "Digit"); ok && len(digit) == 1 && k.mods&modCtrl == 0 {
		return rune(digit[0]), nil
	}

	// A key that types a character is pressed as that character: a
	// letter with Ctrl, its lower case (the key's own name).
	if r := []rune(k.key); len(r) == 1 {
		return r[0], nil
	}

	return 0, fmt.Errorf("browsertest: Safari's WebDriver has no %s key", k.key)
}

// Safari is Safari driven through safaridriver.
type Safari struct {
	cmd     *exec.Cmd
	exited  chan struct{}
	base    string // the driver's URL: http://127.0.0.1:port
	session string // the session's id
	client  *http.Client
	unlock  func()

	// frame is how much larger the window's outside is than the page.
	frame [2]int

	// mu guards everything below.
	mu     sync.Mutex
	errs   []string // the errors of the pages left behind
	closed bool
	output bytes.Buffer // what safaridriver wrote
}

// safariRefusal is a session Safari refused, kept for the rest of the
// process: Safari takes 30 seconds to refuse one, and when it refuses one
// it refuses them all (its automation is off), so each test after the
// first fails at once with the first's error rather than waiting its own
// 30 seconds. Another test process (another package) waits once more.
var safariRefusal struct {
	sync.Mutex
	err error
}

// refuse keeps a session's refusal.
func refuse(err error) {
	safariRefusal.Lock()
	defer safariRefusal.Unlock()

	safariRefusal.err = err
}

// refusedBefore is the refusal of an earlier session in this process, or
// nil.
func refusedBefore() error {
	safariRefusal.Lock()
	defer safariRefusal.Unlock()

	if safariRefusal.err == nil {
		return nil
	}

	return fmt.Errorf("%w; an earlier session in this run was refused, so no other is tried", safariRefusal.err)
}

// FindSafariDriver is safaridriver's path, on macOS.
func FindSafariDriver() (string, error) {
	if runtime.GOOS != "darwin" {
		return "", errors.New("Safari is macOS's")
	}

	if p, err := exec.LookPath("safaridriver"); err == nil {
		return p, nil
	}

	for _, p := range []string{"/usr/bin/safaridriver", "/System/Cryptexes/App/usr/bin/safaridriver"} {
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}

	return "", errors.New("safaridriver isn't installed")
}

// safariStartTimeout is how long a session has to start: Safari may have
// to be launched first.
const safariStartTimeout = 60 * time.Second

// StartSafari starts safaridriver and a session, its window's page
// opts' size.
func StartSafari(opts Options) (*Safari, error) {
	path, err := FindSafariDriver()
	if err != nil {
		return nil, err
	}

	unlock, err := lockSafari()
	if err != nil {
		return nil, err
	}

	if err := refusedBefore(); err != nil {
		unlock()

		return nil, err
	}

	port, err := freePort()
	if err != nil {
		unlock()

		return nil, err
	}

	s := &Safari{
		base:   fmt.Sprintf("http://127.0.0.1:%d", port),
		client: &http.Client{Timeout: safariStartTimeout},
		exited: make(chan struct{}),
		unlock: unlock,
	}

	s.cmd = exec.Command(path, "--port", fmt.Sprint(port))
	s.cmd.Stdout = lockedWriter{&s.mu, &s.output}
	s.cmd.Stderr = lockedWriter{&s.mu, &s.output}

	if err := s.cmd.Start(); err != nil {
		unlock()

		return nil, fmt.Errorf("starting safaridriver: %w", err)
	}

	go func() {
		_ = s.cmd.Wait()
		close(s.exited)
	}()

	if err := s.begin(opts); err != nil {
		_ = s.Close()

		return nil, err
	}

	return s, nil
}

// freePort is a port nothing on the loopback listens at just now.
func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}

	defer l.Close()

	return l.Addr().(*net.TCPAddr).Port, nil
}

// begin waits for the driver, makes the session, and sizes its window.
func (s *Safari) begin(opts Options) error {
	deadline := time.Now().Add(10 * time.Second)

	for {
		var status struct {
			Ready bool `json:"ready"`
		}

		if err := s.command("GET", "/status", nil, &status); err == nil && status.Ready {
			break
		}

		select {
		case <-s.exited:
			return fmt.Errorf("safaridriver ended as it started: %s", s.driverOutput())
		case <-time.After(50 * time.Millisecond):
		}

		if time.Now().After(deadline) {
			return errors.New("safaridriver didn't answer in 10 seconds")
		}
	}

	var made struct {
		SessionID string `json:"sessionId"`
	}

	caps := map[string]any{"capabilities": map[string]any{"alwaysMatch": map[string]any{"browserName": "safari"}}}
	if err := s.command("POST", "/session", caps, &made); err != nil {
		err = fmt.Errorf("%w (is Safari's automation on? run safaridriver --enable again, and quit Safari)", err)

		if we, ok := errors.AsType[*WebDriverError](err); ok && we.Code == "session not created" {
			refuse(err)
		}

		return err
	}

	s.session = made.SessionID

	// The window's frame: the window set to the size, and the page
	// measured in it.
	width, height := opts.size()

	if err := s.setRect(width, height); err != nil {
		return err
	}

	inner, err := s.settledSize(width, height)
	if err != nil {
		return err
	}

	s.frame = [2]int{width - inner[0], height - inner[1]}

	return s.Resize(width, height)
}

// driverOutput is what safaridriver wrote, for an error.
func (s *Safari) driverOutput() string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return strings.TrimSpace(s.output.String())
}

// WebDriverError is a command the driver refused: WebDriver's error code
// ("no such element", "session not created") and its message.
type WebDriverError struct {
	Command string
	Code    string
	Message string
}

func (e *WebDriverError) Error() string {
	return fmt.Sprintf("%s: %s: %s", e.Command, e.Code, e.Message)
}

// command sends one WebDriver command: path is under the driver's URL;
// body, if not nil, is the JSON sent; the answer's value is decoded into
// result, if not nil.
func (s *Safari) command(method, path string, body, result any) error {
	var in io.Reader

	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}

		in = bytes.NewReader(data)
	}

	req, err := http.NewRequest(method, s.base+path, in)
	if err != nil {
		return err
	}

	if body != nil {
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	var answer struct {
		Value json.RawMessage `json:"value"`
	}

	if err := json.Unmarshal(data, &answer); err != nil {
		return fmt.Errorf("%s %s: the answer isn't JSON: %s", method, path, data)
	}

	if resp.StatusCode != http.StatusOK {
		var e struct {
			Error   string `json:"error"`
			Message string `json:"message"`
		}

		_ = json.Unmarshal(answer.Value, &e)

		return &WebDriverError{Command: method + " " + path, Code: e.Error, Message: e.Message}
	}

	if result != nil && len(answer.Value) > 0 && string(answer.Value) != "null" {
		if err := json.Unmarshal(answer.Value, result); err != nil {
			return fmt.Errorf("%s %s: the answer: %w", method, path, err)
		}
	}

	return nil
}

// sessionCommand is a command to the session.
func (s *Safari) sessionCommand(method, path string, body, result any) error {
	return s.command(method, "/session/"+s.session+path, body, result)
}

// Name is "safari".
func (s *Safari) Name() string { return "safari" }

// errorHook is put in each page once it has loaded: it keeps the page's
// errors for Errors.
const errorHook = `
if (!window.__govaxErrors) {
  const errs = [];
  window.__govaxErrors = errs;
  window.addEventListener("error", (e) => errs.push("exception: " + e.message + (e.filename ? " (" + e.filename + ":" + e.lineno + ")" : "")));
  window.addEventListener("unhandledrejection", (e) => errs.push("exception: unhandled rejection " + String(e.reason)));
  const original = console.error;
  console.error = (...args) => { errs.push("console.error: " + args.map(String).join(" ")); original.apply(console, args); };
}
return true;`

// Open loads url (WebDriver waits for the load) and puts the error hook
// in the page. Safari shows its own page for one that can't be reached,
// and WebDriver reports no error, so the server is tried first: one that
// refuses the connection is an error, as it is in Chrome.
func (s *Safari) Open(url string) error {
	if err := reachable(url); err != nil {
		return fmt.Errorf("opening %s: %w", url, err)
	}

	s.keepErrors()

	if err := s.sessionCommand("POST", "/url", map[string]any{"url": url}, nil); err != nil {
		return err
	}

	return s.sessionCommand("POST", "/execute/sync", map[string]any{"script": errorHook, "args": []any{}}, nil)
}

// reachable reports whether an http or https URL's server accepts a
// connection; another URL is taken to be reachable.
func reachable(raw string) error {
	u, err := neturl.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return nil
	}

	host := u.Host
	if u.Port() == "" {
		port := "80"
		if u.Scheme == "https" {
			port = "443"
		}

		host = net.JoinHostPort(u.Hostname(), port)
	}

	conn, err := net.DialTimeout("tcp", host, 10*time.Second)
	if err != nil {
		return err
	}

	return conn.Close()
}

// pageErrors are the errors the hook has kept in the page now.
func (s *Safari) pageErrors() []string {
	var errs []string

	_ = s.sessionCommand("POST", "/execute/sync", map[string]any{
		"script": "return window.__govaxErrors || [];", "args": []any{},
	}, &errs)

	return errs
}

// keepErrors keeps the page's errors before it is left.
func (s *Safari) keepErrors() {
	errs := s.pageErrors()

	s.mu.Lock()
	defer s.mu.Unlock()

	s.errs = append(s.errs, errs...)
}

// Errors are the errors of the pages left and of the page now.
func (s *Safari) Errors() []string {
	now := s.pageErrors()

	s.mu.Lock()
	defer s.mu.Unlock()

	return append(append([]string(nil), s.errs...), now...)
}

// keyAction is one of the Actions API's key actions.
type keyAction struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

// actions performs key actions, then releases every key.
func (s *Safari) actions(acts []keyAction) error {
	if len(acts) == 0 {
		return nil
	}

	body := map[string]any{"actions": []any{map[string]any{"type": "key", "id": "keyboard", "actions": acts}}}

	if err := s.sessionCommand("POST", "/actions", body, nil); err != nil {
		return err
	}

	return s.sessionCommand("DELETE", "/actions", nil, nil)
}

// pressActions are the actions that press and release k, with Ctrl and
// Shift held around it as its modifiers say. WebDriver types a shifted
// character (Z, ~) as itself without holding Shift, so Shift is pressed
// for it here, as a person's finger would.
func pressActions(k keyEvent) ([]keyAction, error) {
	r, err := webDriverKey(k)
	if err != nil {
		return nil, err
	}

	key := string(r)
	acts := []keyAction{{"keyDown", key}, {"keyUp", key}}

	for _, m := range []struct {
		bit int
		key rune
	}{{modShift, webDriverShift}, {modCtrl, webDriverControl}} {
		if k.mods&m.bit != 0 {
			mod := string(m.key)
			acts = append([]keyAction{{"keyDown", mod}}, append(acts, keyAction{"keyUp", mod})...)
		}
	}

	return acts, nil
}

// Key presses and releases a named key.
func (s *Safari) Key(name string) error {
	k, err := namedKey(name)
	if err != nil {
		return err
	}

	acts, err := pressActions(k)
	if err != nil {
		return err
	}

	return s.actions(acts)
}

// Type types text in one round of actions.
func (s *Safari) Type(text string) error {
	var acts []keyAction

	for _, c := range text {
		a, err := pressActions(charKey(c))
		if err != nil {
			return err
		}

		acts = append(acts, a...)
	}

	return s.actions(acts)
}

// Paste inserts text into the page's focused field, with no key events,
// as the browser's own paste command does.
func (s *Safari) Paste(text string) error {
	return s.sessionCommand("POST", "/execute/sync", map[string]any{
		"script": `document.execCommand("insertText", false, arguments[0]); return true;`,
		"args":   []any{text},
	}, nil)
}

// Resize sets the page's inside size through the window's outside, its
// frame added.
func (s *Safari) Resize(width, height int) error {
	if err := s.setRect(width+s.frame[0], height+s.frame[1]); err != nil {
		return err
	}

	inner, err := s.settledSize(width, height)
	if err != nil {
		return err
	}

	if inner != [2]int{width, height} {
		return fmt.Errorf("the page is %d by %d, not %d by %d", inner[0], inner[1], width, height)
	}

	return s.Evaluate("new Promise((ok) => requestAnimationFrame(() => requestAnimationFrame(() => ok(true))))", nil)
}

// setRect sets the window's outside size.
func (s *Safari) setRect(width, height int) error {
	return s.sessionCommand("POST", "/window/rect", map[string]any{"width": width, "height": height}, nil)
}

// settledSize waits for the page to be width by height inside, or to
// stop changing.
func (s *Safari) settledSize(width, height int) ([2]int, error) {
	var last [2]int

	same := 0

	for range 100 {
		var inner [2]int
		if err := s.Evaluate("[innerWidth, innerHeight]", &inner); err != nil {
			return inner, err
		}

		if inner == [2]int{width, height} {
			return inner, nil
		}

		if inner == last {
			same++
		} else {
			same = 0
		}

		if same == 10 {
			return inner, nil
		}

		last = inner

		time.Sleep(20 * time.Millisecond)
	}

	return last, nil
}

// Evaluate runs a JavaScript expression in the page; WebDriver awaits a
// promise it returns.
func (s *Safari) Evaluate(expression string, result any) error {
	err := s.sessionCommand("POST", "/execute/sync", map[string]any{
		"script": "return (" + expression + ");", "args": []any{},
	}, result)
	if err != nil {
		return fmt.Errorf("evaluating %q: %w", expression, err)
	}

	return nil
}

// Screenshot is the window as a PNG, in the screen's pixels (twice the
// CSS pixels on a Retina display).
func (s *Safari) Screenshot() ([]byte, error) {
	var data string
	if err := s.sessionCommand("GET", "/screenshot", nil, &data); err != nil {
		return nil, err
	}

	return base64.StdEncoding.DecodeString(data)
}

// Close ends the session (closing its window) and the driver.
func (s *Safari) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()

		return nil
	}

	s.closed = true
	s.mu.Unlock()

	defer s.unlock()

	var err error

	if s.session != "" {
		err = s.sessionCommand("DELETE", "", nil, nil)
	}

	_ = s.cmd.Process.Kill()
	<-s.exited

	return err
}
