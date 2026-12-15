package browsertest

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
)

// Browser is a web browser under a program's control, showing one page.
// Chrome (over CDP) and Safari (over WebDriver) are its drivers. It is
// shaped for terminal scripts run through a browser (Phase 179's
// Decision 17): keys are named as the scripts name them.
type Browser interface {
	// Name is the browser's: "chrome" or "safari".
	Name() string

	// Open loads url and waits until the page has loaded.
	Open(url string) error

	// Key presses and releases the named key (KEY's names: RETURN, PF1,
	// KP7, UP, CTRL/Z, ...; keys.go has which browser key each is).
	Key(name string) error

	// Type types text, a key for each character, as a US keyboard types
	// it; a carriage return is RETURN, and another control character its
	// CTRL/x key.
	Type(text string) error

	// Paste gives the page text as a paste or an input method gives it:
	// text inserted, with no key events.
	Paste(text string) error

	// Resize makes the page's window width by height CSS pixels inside
	// (the page's innerWidth and innerHeight), as a person dragging its
	// corner would: the page sees a resize event.
	Resize(width, height int) error

	// Evaluate runs a JavaScript expression in the page and decodes its
	// value, which must be JSON's (a number, a string, an array, an
	// object), into result (nil to ignore it). A promise is awaited. An
	// exception is an error. Chrome runs it as if a person had clicked
	// (so a page may ask for full screen or a sound); Safari's WebDriver
	// can't, and its expression must be one expression, not statements.
	Evaluate(expression string, result any) error

	// Screenshot is the page's window as a PNG image.
	Screenshot() ([]byte, error)

	// Errors are the page's errors since the browser started, each a
	// line of text: exceptions not caught, console.error's messages, and
	// the browser's own (a resource that didn't load, a Content Security
	// Policy violation), where the driver can see them.
	Errors() []string

	// Close ends the browser and removes what it kept.
	Close() error
}

// Options are a browser's settings at its start.
type Options struct {
	// Width and Height are the window's inside size in CSS pixels: 1024
	// by 768 if 0.
	Width, Height int

	// Visible shows Chrome's window rather than running it headless, to
	// watch a test. Safari's window is always visible.
	Visible bool
}

func (o Options) size() (int, int) {
	w, h := o.Width, o.Height
	if w <= 0 {
		w = 1024
	}

	if h <= 0 {
		h = 768
	}

	return w, h
}

// The environment variables that choose and find the browser.
const (
	// EnvBrowser names the browser tests use: "chrome" (the default),
	// "safari", or "none" to skip every browser test.
	EnvBrowser = "GOVAX_BROWSER"

	// EnvChrome is Chrome's executable, where it isn't in the usual
	// places (FindChrome).
	EnvChrome = "GOVAX_CHROME"
)

// Start starts the browser GOVAX_BROWSER names (Chrome by default).
func Start(opts Options) (Browser, error) {
	switch name := strings.ToLower(os.Getenv(EnvBrowser)); name {
	case "", "chrome":
		return StartChrome(opts)
	case "safari":
		return StartSafari(opts)
	default:
		return nil, fmt.Errorf("browsertest: %s=%s names no browser this harness drives", EnvBrowser, name)
	}
}

// Available reports whether the browser GOVAX_BROWSER names can be
// started here, and if not, why not.
func Available() (bool, string) {
	switch name := strings.ToLower(os.Getenv(EnvBrowser)); name {
	case "none":
		return false, EnvBrowser + "=none"
	case "", "chrome":
		if _, err := FindChrome(); err != nil {
			return false, err.Error()
		}

		return true, ""
	case "safari":
		if _, err := FindSafariDriver(); err != nil {
			return false, err.Error()
		}

		return true, ""
	default:
		return false, fmt.Sprintf("%s=%s names no browser this harness drives", EnvBrowser, name)
	}
}

// ForTest starts the browser for a test, or skips the test, saying why,
// when there is none. The browser is closed when the test ends; a test
// that failed has its page's errors logged first.
func ForTest(t testing.TB, opts Options) Browser {
	t.Helper()

	if ok, why := Available(); !ok {
		t.Skipf("no browser to test with: %s", why)
	}

	b, err := Start(opts)
	if err != nil {
		t.Fatalf("starting the browser: %v", err)
	}

	t.Cleanup(func() {
		if t.Failed() {
			for _, e := range b.Errors() {
				t.Logf("the page's error: %s", e)
			}
		}

		switch err := b.Close(); {
		case errors.Is(err, ErrKilled):
			t.Logf("closing the browser: %v", err)
		case err != nil:
			t.Errorf("closing the browser: %v", err)
		}
	})

	return b
}

// NoErrors fails the test if the page has had errors.
func NoErrors(t testing.TB, b Browser) {
	t.Helper()

	for _, e := range b.Errors() {
		t.Errorf("the page's error: %s", e)
	}
}
