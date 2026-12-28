package browsertest

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Chrome is Google Chrome (or Chromium) driven over the DevTools
// protocol: started with a scratch profile and a debugging port, one page
// attached, and that page's errors collected.
type Chrome struct {
	cmd     *exec.Cmd
	exited  chan struct{} // closed when the process has ended
	profile string        // the scratch profile directory
	cdp     *CDP

	// target is the page's target id, session its session's id, window
	// the window holding it.
	target  string
	session string
	window  int

	// frame is how much larger the window's bounds are than the page in
	// it, width and height: the browser's own bar, which even a headless
	// Chrome's window counts (measured at the start).
	frame [2]int

	logFile string // the host file Chrome's output goes to

	// mu guards everything below.
	mu     sync.Mutex
	errs   []string
	loaded chan struct{} // closed by the next load event; nil if none is awaited
	closed bool
}

// chromePaths are where Chrome is usually installed, by operating system.
var chromePaths = map[string][]string{
	"darwin": {
		"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
		"/Applications/Chromium.app/Contents/MacOS/Chromium",
		"/Applications/Google Chrome Canary.app/Contents/MacOS/Google Chrome Canary",
	},
	"linux": {
		"/usr/bin/google-chrome",
		"/usr/bin/google-chrome-stable",
		"/usr/bin/chromium",
		"/usr/bin/chromium-browser",
		"/snap/bin/chromium",
	},
	"windows": {
		`C:\Program Files\Google\Chrome\Application\chrome.exe`,
		`C:\Program Files (x86)\Google\Chrome\Application\chrome.exe`,
	},
}

// FindChrome is Chrome's executable: GOVAX_CHROME if it is set, or the
// first of the usual places that has it.
func FindChrome() (string, error) {
	if p := os.Getenv(EnvChrome); p != "" {
		if _, err := os.Stat(p); err != nil {
			return "", fmt.Errorf("%s=%s: %w", EnvChrome, p, err)
		}

		return p, nil
	}

	for _, p := range chromePaths[runtime.GOOS] {
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}

	return "", fmt.Errorf("Chrome isn't installed where it usually is; set %s to its executable", EnvChrome)
}

// chromeStartTimeout is how long Chrome has to open its debugging port.
// A Chrome alone starts in half a second; ninety started at once on an
// 18-core host took up to 11 seconds each, and beside a full run of
// govax's tests one has taken over 30. The limit is there to end a wait
// for a Chrome that will never start, so it is generous.
const chromeStartTimeout = 2 * time.Minute

// devToolsListening matches the line Chrome writes to its standard error
// when its debugging port is open, which gives the port and the
// browser's WebSocket path. The line's end is matched too, so that a
// line Chrome is still writing isn't taken for a whole one.
var devToolsListening = regexp.MustCompile(`DevTools listening on ws://[^:/\s]+:(\d+)(/\S+)\r?\n`)

// StartChrome starts Chrome with a page attached, at about:blank.
func StartChrome(opts Options) (*Chrome, error) {
	path, err := FindChrome()
	if err != nil {
		return nil, err
	}

	profile, err := os.MkdirTemp("", "govax-chrome-")
	if err != nil {
		return nil, err
	}

	width, height := opts.size()

	// The flags: a debugging port of Chrome's choosing, written to the
	// profile's DevToolsActivePort; no first-run dialogs, sync,
	// extensions, or background traffic; macOS's keychain left alone (it
	// would ask the user for a password); one CSS pixel to a device
	// pixel, so a screenshot is the window's size.
	args := []string{
		"--remote-debugging-port=0",
		"--user-data-dir=" + profile,
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-background-networking",
		"--disable-component-update",
		"--disable-default-apps",
		"--disable-extensions",
		"--disable-sync",
		"--mute-audio",
		"--use-mock-keychain",
		"--password-store=basic",
		"--force-device-scale-factor=1",
		"--disable-backgrounding-occluded-windows",
		"--disable-renderer-backgrounding",
		"--disable-background-timer-throttling",
		"--hide-scrollbars",
		fmt.Sprintf("--window-size=%d,%d", width, height),
	}

	if !opts.Visible {
		args = append(args, "--headless=new")
	}

	args = append(args, "about:blank")

	// Chrome's output goes to a host file, not a pipe: Wait waits for
	// every process holding a pipe it copies, and a helper Chrome started
	// may outlive the browser with it open, so that the browser seemed
	// not to end. With a file, Wait is the browser's own end.
	log, err := os.CreateTemp("", "govax-chrome-*.log")
	if err != nil {
		_ = os.RemoveAll(profile)

		return nil, err
	}

	c := &Chrome{profile: profile, logFile: log.Name(), exited: make(chan struct{})}
	c.cmd = exec.Command(path, args...)
	c.cmd.Stderr = log
	c.cmd.Stdout = log

	err = c.cmd.Start()

	// Chrome has the file now; ours is closed.
	_ = log.Close()

	if err != nil {
		_ = os.RemoveAll(profile)
		_ = os.Remove(c.logFile)

		return nil, fmt.Errorf("starting Chrome: %w", err)
	}

	go func() {
		_ = c.cmd.Wait()
		close(c.exited)
	}()

	if err := c.attach(width, height); err != nil {
		_ = c.Close()

		return nil, err
	}

	return c, nil
}

// lockedWriter is a writer under a mutex, for Chrome's output.
type lockedWriter struct {
	mu *sync.Mutex
	b  *bytes.Buffer
}

func (w lockedWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.b.Write(p)
}

// attach waits for Chrome's debugging port, connects, finds the page
// Chrome opened, attaches to it, and enables the events the driver
// collects; and gives the page the size asked for.
func (c *Chrome) attach(width, height int) error {
	address, path, err := c.devToolsPort()
	if err != nil {
		return err
	}

	c.cdp, err = DialCDP(address, path)
	if err != nil {
		return fmt.Errorf("connecting to Chrome's DevTools: %w", err)
	}

	var targets struct {
		TargetInfos []struct {
			TargetID string `json:"targetId"`
			Type     string `json:"type"`
		} `json:"targetInfos"`
	}

	if err := c.cdp.Call("", "Target.getTargets", nil, &targets); err != nil {
		return err
	}

	for _, t := range targets.TargetInfos {
		if t.Type == "page" {
			c.target = t.TargetID

			break
		}
	}

	if c.target == "" {
		var made struct {
			TargetID string `json:"targetId"`
		}

		if err := c.cdp.Call("", "Target.createTarget", map[string]any{"url": "about:blank"}, &made); err != nil {
			return err
		}

		c.target = made.TargetID
	}

	var attached struct {
		SessionID string `json:"sessionId"`
	}

	if err := c.cdp.Call("", "Target.attachToTarget", map[string]any{"targetId": c.target, "flatten": true}, &attached); err != nil {
		return err
	}

	c.session = attached.SessionID

	c.cdp.On("Page.loadEventFired", c.onLoad)
	c.cdp.On("Runtime.exceptionThrown", c.onException)
	c.cdp.On("Runtime.consoleAPICalled", c.onConsole)
	c.cdp.On("Log.entryAdded", c.onLog)

	for _, m := range []string{"Page.enable", "Runtime.enable", "Log.enable"} {
		if err := c.call(m, nil, nil); err != nil {
			return err
		}
	}

	var window struct {
		WindowID int `json:"windowId"`
	}

	if err := c.cdp.Call("", "Browser.getWindowForTarget", map[string]any{"targetId": c.target}, &window); err != nil {
		return err
	}

	c.window = window.WindowID

	return c.measureFrame(width, height)
}

// measureFrame finds the window's frame (Chrome.frame) by giving the
// window width by height and seeing what the page gets, then gives the
// page that size.
func (c *Chrome) measureFrame(width, height int) error {
	if err := c.setBounds(width, height); err != nil {
		return err
	}

	inner, err := c.settledSize(width, height)
	if err != nil {
		return err
	}

	c.frame = [2]int{width - inner[0], height - inner[1]}

	return c.Resize(width, height)
}

// devToolsPort waits for Chrome to say where its debugging port is, and
// gives the port's address and the browser's WebSocket path. Chrome says
// it twice: in a line on its standard error (devToolsListening), and in
// the file DevToolsActivePort in its profile, the port on one line and
// the path on the next. Whichever comes first is used: on a busy host
// Chrome writes the file seconds after the line.
func (c *Chrome) devToolsPort() (address, path string, err error) {
	file := filepath.Join(c.profile, "DevToolsActivePort")
	deadline := time.Now().Add(chromeStartTimeout)

	for {
		if data, err := os.ReadFile(file); err == nil {
			lines := strings.Split(strings.TrimSpace(string(data)), "\n")
			if len(lines) == 2 {
				if _, err := strconv.Atoi(strings.TrimSpace(lines[0])); err == nil {
					return "127.0.0.1:" + strings.TrimSpace(lines[0]), strings.TrimSpace(lines[1]), nil
				}
			}
		}

		if data, err := os.ReadFile(c.logFile); err == nil {
			if m := devToolsListening.FindSubmatch(data); m != nil {
				return "127.0.0.1:" + string(m[1]), string(m[2]), nil
			}
		}

		select {
		case <-c.exited:
			return "", "", fmt.Errorf("Chrome ended as it started: %s", c.output())
		case <-time.After(50 * time.Millisecond):
		}

		if time.Now().After(deadline) {
			return "", "", fmt.Errorf("Chrome didn't open its DevTools port in %s: %s", chromeStartTimeout, c.output())
		}
	}
}

// output is the last of what Chrome wrote, for an error.
func (c *Chrome) output() string {
	data, _ := os.ReadFile(c.logFile)

	s := strings.TrimSpace(string(data))
	if len(s) > 2000 {
		s = "..." + s[len(s)-2000:]
	}

	return s
}

// call sends a command to the page's session.
func (c *Chrome) call(method string, params, result any) error {
	return c.cdp.Call(c.session, method, params, result)
}

// Name is "chrome".
func (c *Chrome) Name() string { return "chrome" }

// onLoad is told of a load event: it ends Open's wait.
func (c *Chrome) onLoad(session string, _ json.RawMessage) {
	if session != c.session {
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if c.loaded != nil {
		close(c.loaded)
		c.loaded = nil
	}
}

// onException collects an exception the page didn't catch.
func (c *Chrome) onException(_ string, params json.RawMessage) {
	var p struct {
		ExceptionDetails exceptionDetails `json:"exceptionDetails"`
	}

	if json.Unmarshal(params, &p) == nil {
		c.addError("exception: " + p.ExceptionDetails.String())
	}
}

// onConsole collects console.error and console.assert's messages.
func (c *Chrome) onConsole(_ string, params json.RawMessage) {
	var p struct {
		Type string `json:"type"`
		Args []struct {
			Value       any    `json:"value"`
			Description string `json:"description"`
		} `json:"args"`
	}

	if json.Unmarshal(params, &p) != nil || (p.Type != "error" && p.Type != "assert") {
		return
	}

	parts := make([]string, 0, len(p.Args))

	for _, a := range p.Args {
		switch {
		case a.Value != nil:
			parts = append(parts, fmt.Sprint(a.Value))
		default:
			parts = append(parts, a.Description)
		}
	}

	c.addError("console." + p.Type + ": " + strings.Join(parts, " "))
}

// onLog collects the browser's own errors about the page: a resource
// that didn't load, a Content Security Policy violation.
func (c *Chrome) onLog(_ string, params json.RawMessage) {
	var p struct {
		Entry struct {
			Source string `json:"source"`
			Level  string `json:"level"`
			Text   string `json:"text"`
			URL    string `json:"url"`
		} `json:"entry"`
	}

	if json.Unmarshal(params, &p) != nil || p.Entry.Level != "error" {
		return
	}

	text := p.Entry.Source + ": " + p.Entry.Text
	if p.Entry.URL != "" {
		text += " (" + p.Entry.URL + ")"
	}

	c.addError(text)
}

func (c *Chrome) addError(text string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.errs = append(c.errs, text)
}

// Errors are the page's errors so far.
func (c *Chrome) Errors() []string {
	c.mu.Lock()
	defer c.mu.Unlock()

	return append([]string(nil), c.errs...)
}

// exceptionDetails is CDP's account of an exception.
type exceptionDetails struct {
	Text       string `json:"text"`
	LineNumber int    `json:"lineNumber"`
	URL        string `json:"url"`
	Exception  *struct {
		Description string `json:"description"`
		Value       any    `json:"value"`
	} `json:"exception"`
}

func (d exceptionDetails) String() string {
	s := d.Text

	if d.Exception != nil {
		switch {
		case d.Exception.Description != "":
			s += " " + d.Exception.Description
		case d.Exception.Value != nil:
			s += " " + fmt.Sprint(d.Exception.Value)
		}
	}

	if d.URL != "" {
		s += fmt.Sprintf(" (%s:%d)", d.URL, d.LineNumber+1)
	}

	return s
}

// loadTimeout is how long Open waits for a page to load.
const loadTimeout = 30 * time.Second

// Open loads url and waits for its load event.
func (c *Chrome) Open(url string) error {
	loaded := make(chan struct{})

	c.mu.Lock()
	c.loaded = loaded
	c.mu.Unlock()

	var nav struct {
		ErrorText string `json:"errorText"`
	}

	if err := c.call("Page.navigate", map[string]any{"url": url}, &nav); err != nil {
		return err
	}

	if nav.ErrorText != "" {
		return fmt.Errorf("opening %s: %s", url, nav.ErrorText)
	}

	select {
	case <-loaded:
		return nil
	case <-c.cdp.Done():
		return fmt.Errorf("opening %s: %w", url, ErrCDPClosed)
	case <-time.After(loadTimeout):
		return fmt.Errorf("opening %s: the page didn't load in %s", url, loadTimeout)
	}
}

// Key presses and releases a named key.
func (c *Chrome) Key(name string) error {
	k, err := namedKey(name)
	if err != nil {
		return err
	}

	return c.press(k)
}

// Type types text, a key a character.
func (c *Chrome) Type(text string) error {
	for _, r := range text {
		if err := c.press(charKey(r)); err != nil {
			return err
		}
	}

	return nil
}

// modifierKeys are the modifiers' own keys, pressed before a key they
// modify and released after it, as a person's fingers do.
var modifierKeys = []struct {
	bit int
	k   keyEvent
}{
	{modCtrl, keyEvent{key: "Control", code: "ControlLeft", vk: 17, location: 1}},
	{modShift, keyEvent{key: "Shift", code: "ShiftLeft", vk: 16, location: 1}},
}

// press sends a key's events: its modifiers down, the key down and up,
// the modifiers up. A key that types text goes down as "keyDown" with
// the text, which the page sees as a keydown and then, if it didn't
// cancel it, a keypress and the text's input; another as "rawKeyDown",
// a keydown alone.
func (c *Chrome) press(k keyEvent) error {
	held := 0

	for _, m := range modifierKeys {
		if k.mods&m.bit != 0 {
			held |= m.bit
			if err := c.dispatch("rawKeyDown", m.k, held); err != nil {
				return err
			}
		}
	}

	down := "rawKeyDown"
	if k.text != "" {
		down = "keyDown"
	}

	if err := c.dispatch(down, k, k.mods); err != nil {
		return err
	}

	if err := c.dispatch("keyUp", k, k.mods); err != nil {
		return err
	}

	for i := len(modifierKeys) - 1; i >= 0; i-- {
		m := modifierKeys[i]
		if k.mods&m.bit != 0 {
			held &^= m.bit
			if err := c.dispatch("keyUp", m.k, held); err != nil {
				return err
			}
		}
	}

	return nil
}

// dispatch sends one key event.
func (c *Chrome) dispatch(kind string, k keyEvent, mods int) error {
	p := map[string]any{
		"type":                  kind,
		"key":                   k.key,
		"code":                  k.code,
		"windowsVirtualKeyCode": k.vk,
		"modifiers":             mods,
		"location":              k.location,
		"isKeypad":              k.location == locationKeypad,
	}

	if kind == "keyDown" && k.text != "" {
		p["text"] = k.text
		p["unmodifiedText"] = k.text
	}

	return c.call("Input.dispatchKeyEvent", p, nil)
}

// Paste inserts text as an input method would.
func (c *Chrome) Paste(text string) error {
	return c.call("Input.insertText", map[string]any{"text": text}, nil)
}

// Resize sets the page's inside size through the window's bounds, as a
// person's resize does: the page sees a resize event, and its
// innerWidth and innerHeight follow. The window is the page's size and
// its frame, in one step, so the page sees no size between; should the
// page not be the size asked for (the frame changed), the frame is
// measured again and the window set once more.
func (c *Chrome) Resize(width, height int) error {
	if err := c.setBounds(width+c.frame[0], height+c.frame[1]); err != nil {
		return err
	}

	inner, err := c.settledSize(width, height)
	if err != nil {
		return err
	}

	if inner == [2]int{width, height} {
		return c.nextFrames()
	}

	c.frame[0] += width - inner[0]
	c.frame[1] += height - inner[1]

	if err := c.setBounds(width+c.frame[0], height+c.frame[1]); err != nil {
		return err
	}

	if inner, err = c.settledSize(width, height); err == nil && inner != [2]int{width, height} {
		err = fmt.Errorf("the page is %d by %d, not %d by %d", inner[0], inner[1], width, height)
	}

	if err != nil {
		return err
	}

	return c.nextFrames()
}

// nextFrames waits for the page's next two frames: a browser fires the
// resize event as it draws the next one.
func (c *Chrome) nextFrames() error {
	return c.Evaluate("new Promise((ok) => requestAnimationFrame(() => requestAnimationFrame(() => ok(true))))", nil)
}

// settledSize waits for the page's inside size to be width by height,
// or, if it doesn't come, to stop changing: a window's new bounds reach
// the page a little after the call that set them.
func (c *Chrome) settledSize(width, height int) ([2]int, error) {
	var last [2]int

	same := 0

	for range 100 {
		var inner [2]int
		if err := c.Evaluate("[innerWidth, innerHeight]", &inner); err != nil {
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

// setBounds sets the window's outside size.
func (c *Chrome) setBounds(width, height int) error {
	return c.cdp.Call("", "Browser.setWindowBounds", map[string]any{
		"windowId": c.window,
		"bounds":   map[string]any{"width": width, "height": height, "windowState": "normal"},
	}, nil)
}

// Evaluate runs a JavaScript expression in the page, as if in answer to
// a person's click or key (userGesture), so that what a browser allows
// only then (full screen, a sound) may be tested.
func (c *Chrome) Evaluate(expression string, result any) error {
	var r struct {
		Result struct {
			Type  string          `json:"type"`
			Value json.RawMessage `json:"value"`
		} `json:"result"`
		ExceptionDetails *exceptionDetails `json:"exceptionDetails"`
	}

	if err := c.call("Runtime.evaluate", map[string]any{
		"expression":    expression,
		"returnByValue": true,
		"awaitPromise":  true,
		"userGesture":   true,
	}, &r); err != nil {
		return err
	}

	if r.ExceptionDetails != nil {
		return fmt.Errorf("evaluating %q: %s", expression, r.ExceptionDetails)
	}

	if result == nil || len(r.Result.Value) == 0 {
		return nil
	}

	if err := json.Unmarshal(r.Result.Value, result); err != nil {
		return fmt.Errorf("evaluating %q: its value: %w", expression, err)
	}

	return nil
}

// Screenshot is the page's window as a PNG.
func (c *Chrome) Screenshot() ([]byte, error) {
	var r struct {
		Data string `json:"data"`
	}

	if err := c.call("Page.captureScreenshot", map[string]any{"format": "png"}, &r); err != nil {
		return nil, err
	}

	return base64.StdEncoding.DecodeString(r.Data)
}

// ErrKilled is Close's error when the browser didn't end when asked and
// was killed: under a loaded machine's tests, a slow Chrome, not a
// failure of what a test tests (ForTest logs it).
var ErrKilled = errors.New("Chrome didn't end when asked, and was killed")

// chromeCloseTimeout is how long Chrome has to end once asked.
const chromeCloseTimeout = 10 * time.Second

// Close asks Chrome to end, kills it if it doesn't, and removes its
// profile.
func (c *Chrome) Close() error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()

		return nil
	}

	c.closed = true
	c.mu.Unlock()

	if c.cdp != nil {
		// Chrome ends without answering, so the call's error is no news.
		_ = c.cdp.CallTimeout("", "Browser.close", nil, nil, 2*time.Second)
	}

	var err error

	select {
	case <-c.exited:
	case <-time.After(chromeCloseTimeout):
		_ = c.cmd.Process.Kill()
		<-c.exited

		err = ErrKilled
	}

	if c.cdp != nil {
		_ = c.cdp.Close()
	}

	_ = os.Remove(c.logFile)

	// Chrome's helper processes may still hold files in the profile for
	// a moment after the browser has gone.
	for range 50 {
		if e := os.RemoveAll(c.profile); e == nil {
			break
		}

		time.Sleep(100 * time.Millisecond)
	}

	return err
}
