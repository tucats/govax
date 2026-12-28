package browsertest

import (
	"bytes"
	"errors"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/vtscreen"
)

// testPage is the harness's own page for its tests: it records each
// keydown (cancelling it, as a terminal does), each text input, and each
// resize, in window.seen, and has a text field for Paste.
const testPage = `<!DOCTYPE html>
<html><head><meta charset="utf-8"><title>harness</title><link rel="icon" href="data:,"></head>
<body><input id="field" autofocus>
<script>
window.seen = { keys: [], text: "", resizes: 0, sizes: [] };
document.addEventListener("keydown", (e) => {
  const mods = (e.ctrlKey ? "C" : "") + (e.shiftKey ? "S" : "") + (e.altKey ? "A" : "") + (e.metaKey ? "M" : "");
  if (e.key === "Control" || e.key === "Shift") return;
  window.seen.keys.push(e.key + "|" + e.code + "|" + e.location + "|" + mods);
  if (!window.passText) e.preventDefault();
});
document.getElementById("field").addEventListener("input", (e) => { window.seen.text = e.target.value; });
window.addEventListener("resize", () => { window.seen.resizes++; window.seen.sizes.push(innerWidth + "x" + innerHeight); });
</script></body></html>`

// errorPage has three errors: an exception, a console.error, and an
// image that isn't there. The first two come after the load, when
// Safari's driver has put its hook in the page.
const errorPage = `<!DOCTYPE html>
<html><head><meta charset="utf-8"><link rel="icon" href="data:,"></head>
<body><img src="/missing.png">
<script>
setTimeout(() => {
  console.error("something", 42);
  console.log("not an error");
}, 50);
setTimeout(() => { throw new Error("thrown"); }, 50);
</script></body></html>`

// servePages serves the test pages: / and /errors.
func servePages(t *testing.T) string {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")

		switch r.URL.Path {
		case "/":
			_, _ = w.Write([]byte(testPage))
		case "/errors":
			_, _ = w.Write([]byte(errorPage))
		default:
			http.NotFound(w, r)
		}
	}))

	t.Cleanup(srv.Close)

	return srv.URL
}

type seen struct {
	Keys    []string
	Text    string
	Resizes int
	Sizes   []string
}

func readSeen(t *testing.T, b Browser) seen {
	t.Helper()

	var s seen
	if err := b.Evaluate("window.seen", &s); err != nil {
		t.Fatal(err)
	}

	return s
}

// TestBrowserKeys: named keys reach the page as the key table says, the
// keypad's with their Numpad codes and location 3, Ctrl's with ctrlKey;
// typed text's keys are a US keyboard's; a key the page doesn't cancel
// types its text.
func TestBrowserKeys(t *testing.T) {
	t.Parallel()

	b := ForTest(t, Options{})
	url := servePages(t)

	if err := b.Open(url); err != nil {
		t.Fatal(err)
	}

	// Safari's WebDriver has no F13 to F20, so no DO: the page sees FIND
	// twice there.
	last := "DO"
	if b.Name() == "safari" {
		last = "FIND"
	}

	for _, name := range []string{"RETURN", "PF1", "KP7", "ENTER", "UP", "CTRL/Z", "CTRL/~", "DELETE", "FIND", last} {
		if err := b.Key(name); err != nil {
			t.Fatal(err)
		}
	}

	if err := b.Type("aZ1?\r"); err != nil {
		t.Fatal(err)
	}

	// Safari puts a Mac's arrow keys on the keypad (location 3), as
	// macOS flags them; the page goes by their code.
	arrow := "ArrowUp|ArrowUp|0|"
	if b.Name() == "safari" {
		arrow = "ArrowUp|ArrowUp|3|"
	}

	want := []string{
		"Enter|Enter|0|", "Clear|NumLock|3|", "7|Numpad7|3|", "Enter|NumpadEnter|3|", arrow,
		"z|KeyZ|0|C", "~|Backquote|0|CS", "Backspace|Backspace|0|", "Home|Home|0|", lastSeen(b.Name()),
		"a|KeyA|0|", "Z|KeyZ|0|S", "1|Digit1|0|", "?|Slash|0|S", "Enter|Enter|0|",
	}

	s := readSeen(t, b)
	if got := strings.Join(s.Keys, " "); got != strings.Join(want, " ") {
		t.Errorf("the page saw:\n%s\nwant:\n%s", got, strings.Join(want, " "))
	}

	if s.Text != "" {
		t.Errorf("cancelled keys typed %q", s.Text)
	}

	// Uncancelled, the keys type into the field.
	if err := b.Evaluate("window.passText = true", nil); err != nil {
		t.Fatal(err)
	}

	if err := b.Type("Hi 7"); err != nil {
		t.Fatal(err)
	}

	if err := b.Key("KP7"); err != nil {
		t.Fatal(err)
	}

	if s := readSeen(t, b); s.Text != "Hi 77" {
		t.Errorf("the field has %q", s.Text)
	}

	if err := b.Key("BREAK"); err == nil {
		t.Error("BREAK was pressed")
	}

	// Every named key and every character a US keyboard types, and the
	// page is still the one in front: no key is a browser command.
	// (Windows' key codes given as the native ones, which on a Mac are
	// other keys, made typing SYSTEM hide the page.)
	pressed := 0

	for _, name := range vtscreen.KeyNames() {
		if name == "BREAK" || !canPress(b, name) {
			continue
		}

		if err := b.Key(name); err != nil {
			t.Fatal(err)
		}

		pressed++
	}

	for c := rune(0x20); c < 0x7f; c++ {
		if err := b.Type(string(c)); err != nil {
			t.Fatal(err)
		}
	}

	var front struct {
		Visible bool
		Keys    int
	}

	if err := b.Evaluate(`({visible: document.visibilityState === "visible", keys: window.seen.keys.length})`, &front); err != nil {
		t.Fatal(err)
	}

	if !front.Visible || front.Keys < pressed+95 {
		t.Errorf("after every key the page is %+v", front)
	}

	// Each character typed reached the page as its own key (Safari gave
	// a dead key for the digit row's shifted characters: webDriverKey).
	if s := readSeen(t, b); len(s.Keys) >= 95 {
		for i, k := range s.Keys[len(s.Keys)-95:] {
			if c := string(rune(0x20 + i)); !strings.HasPrefix(k, c+"|") {
				t.Errorf("typing %q, the page saw %s", c, k)
			}
		}
	}

	if err := b.Key("NOSUCHKEY"); err == nil {
		t.Error("NOSUCHKEY was pressed")
	}

	NoErrors(t, b)
}

// lastSeen is what the page sees of TestBrowserKeys' last key: DO
// (F16), or FIND again in Safari.
func lastSeen(browser string) string {
	if browser == "safari" {
		return "Home|Home|0|"
	}

	return "F16|F16|0|"
}

// canPress reports whether b's driver can press the named key: Safari's
// WebDriver has no F13 to F20.
func canPress(b Browser, name string) bool {
	if b.Name() != "safari" {
		return true
	}

	k, err := namedKey(name)
	if err != nil {
		return false
	}

	_, err = webDriverKey(k)

	return err == nil
}

// TestBrowserPaste: Paste inserts text with no key events.
func TestBrowserPaste(t *testing.T) {
	t.Parallel()

	b := ForTest(t, Options{})
	url := servePages(t)

	if err := b.Open(url); err != nil {
		t.Fatal(err)
	}

	if err := b.Evaluate(`document.getElementById("field").focus()`, nil); err != nil {
		t.Fatal(err)
	}

	if err := b.Paste("pasted text"); err != nil {
		t.Fatal(err)
	}

	if s := readSeen(t, b); s.Text != "pasted text" || len(s.Keys) != 0 {
		t.Errorf("the page saw %+v", s)
	}
}

// TestBrowserResize: the page starts at the size asked for, and a resize
// is a resize event with innerWidth and innerHeight following; a
// screenshot is a PNG of the window's size.
func TestBrowserResize(t *testing.T) {
	t.Parallel()

	b := ForTest(t, Options{Width: 800, Height: 600})
	url := servePages(t)

	if err := b.Open(url); err != nil {
		t.Fatal(err)
	}

	size := func() [2]int {
		var s [2]int
		if err := b.Evaluate("[innerWidth, innerHeight]", &s); err != nil {
			t.Fatal(err)
		}

		return s
	}

	if s := size(); s != [2]int{800, 600} {
		t.Errorf("the page starts at %v", s)
	}

	if err := b.Resize(640, 480); err != nil {
		t.Fatal(err)
	}

	if s := size(); s != [2]int{640, 480} {
		t.Errorf("after the resize the page is %v", s)
	}

	// The page saw the new size, and no other on the way.
	if s := readSeen(t, b); s.Resizes == 0 {
		t.Error("the page saw no resize event")
	} else {
		for _, size := range s.Sizes {
			if size != "640x480" {
				t.Errorf("the page saw the sizes %v", s.Sizes)

				break
			}
		}
	}

	shot, err := b.Screenshot()
	if err != nil {
		t.Fatal(err)
	}

	img, err := png.Decode(bytes.NewReader(shot))
	if err != nil {
		t.Fatal(err)
	}

	// Chrome's is in CSS pixels; Safari's in the screen's, which may be
	// two or three to a CSS pixel.
	if r := img.Bounds(); r.Dx()%640 != 0 || r.Dy()%480 != 0 || r.Dx()/640 != r.Dy()/480 || b.Name() == "chrome" && r.Dx() != 640 {
		t.Errorf("the screenshot is %v", r)
	}
}

// TestBrowserErrors: an exception, a console.error, and a resource that
// didn't load are collected; console.log isn't.
func TestBrowserErrors(t *testing.T) {
	t.Parallel()

	b := ForTest(t, Options{})
	url := servePages(t)

	if err := b.Open(url + "/errors"); err != nil {
		t.Fatal(err)
	}

	// The errors come after the load, from a timer: wait for them.
	if err := b.Evaluate("new Promise((ok) => setTimeout(() => ok(true), 200))", nil); err != nil {
		t.Fatal(err)
	}

	errs := strings.Join(b.Errors(), "\n")

	// Safari's driver sees no resource's failure, and its exception's
	// text is the error's message alone.
	wants := []string{"console.error: something 42", "exception: Uncaught Error: thrown", "missing.png"}
	if b.Name() == "safari" {
		wants = []string{"console.error: something 42", "exception: ", "thrown"}
	}

	for _, want := range wants {
		if !strings.Contains(errs, want) {
			t.Errorf("no %q among the errors:\n%s", want, errs)
		}
	}

	if strings.Contains(errs, "not an error") {
		t.Errorf("console.log was taken as an error:\n%s", errs)
	}
}

// TestBrowserEvaluate: values come back as JSON's; an exception is an
// error; a promise is awaited.
func TestBrowserEvaluate(t *testing.T) {
	t.Parallel()

	b := ForTest(t, Options{})

	var v struct {
		A int
		B []string
	}

	if err := b.Evaluate(`({a: 6 * 7, b: ["x", "y"]})`, &v); err != nil || v.A != 42 || strings.Join(v.B, ",") != "x,y" {
		t.Errorf("the value: %+v, %v", v, err)
	}

	var n int
	if err := b.Evaluate("Promise.resolve(5)", &n); err != nil || n != 5 {
		t.Errorf("the promise: %d, %v", n, err)
	}

	if err := b.Evaluate(`(() => { throw new Error("no way") })()`, nil); err == nil || !strings.Contains(err.Error(), "no way") {
		t.Errorf("the exception: %v", err)
	}
}

// TestBrowserOpenRefused: a page that can't load is an error.
func TestBrowserOpenRefused(t *testing.T) {
	t.Parallel()

	b := ForTest(t, Options{})

	// A port that was listening and isn't now.
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()

	if err := b.Open(url); err == nil || b.Name() == "chrome" && !strings.Contains(err.Error(), "ERR_CONNECTION_REFUSED") {
		t.Errorf("the error: %v", err)
	}
}

// TestChromeClose: Close ends Chrome and removes its profile.
func TestChromeClose(t *testing.T) {
	t.Parallel()

	if strings.EqualFold(os.Getenv(EnvBrowser), "none") {
		t.Skip(EnvBrowser + "=none")
	}

	if _, err := FindChrome(); err != nil {
		t.Skip(err)
	}

	c, err := StartChrome(Options{})
	if err != nil {
		t.Fatal(err)
	}

	// A Chrome too slow to end when asked is killed (ErrKilled), which a
	// loaded host brings about and is no failure of Close: what Close
	// promises is below, that Chrome is gone and its profile with it.
	if err := c.Close(); errors.Is(err, ErrKilled) {
		t.Log(err)
	} else if err != nil {
		t.Error(err)
	}

	select {
	case <-c.exited:
	default:
		t.Error("Chrome is still running")
	}

	if _, err := os.Stat(c.profile); !os.IsNotExist(err) {
		t.Errorf("the profile %s is still there: %v", c.profile, err)
	}

	if err := c.Close(); err != nil {
		t.Errorf("a second Close: %v", err)
	}
}

// TestKeyTable: every key name a script may use but BREAK has a browser
// key, and no browser key is two names' unless they send the same bytes
// (BACKSPACE and CTRL/H, LINEFEED and CTRL/J).
func TestKeyTable(t *testing.T) {
	t.Parallel()

	owner := map[string]string{}
	scr := vtscreen.New(80, 24)

	for _, name := range vtscreen.KeyNames() {
		k, err := namedKey(name)
		if name == "BREAK" {
			if err == nil {
				t.Error("BREAK has a key")
			}

			continue
		}

		if err != nil {
			t.Errorf("%s: %v", name, err)

			continue
		}

		id := k.key + "|" + k.code + "|" + string(rune('0'+k.mods))
		if other, ok := owner[id]; ok {
			a, _ := scr.Key(name)
			b, _ := scr.Key(other)

			if !bytes.Equal(a, b) {
				t.Errorf("%s and %s are both %s", name, other, id)
			}
		}

		owner[id] = name
	}

	// Ctrl with a character typed is that character's CTRL key.
	if k := charKey(0x1a); k.code != "KeyZ" || k.mods != modCtrl {
		t.Errorf("^Z is %+v", k)
	}

	if k := charKey(0x1f); k.code != "Minus" || k.mods != modCtrl|modShift {
		t.Errorf("^_ is %+v", k)
	}
}
