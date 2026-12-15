package browsertest

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/vtscreen"
)

// TestWebDriverKeys: every key name has a WebDriver key but F13 to F20
// (HELP and DO among them), which WebDriver lacks; Ctrl is held around
// its key.
func TestWebDriverKeys(t *testing.T) {
	t.Parallel()

	var missing []string

	for _, name := range vtscreen.KeyNames() {
		if name == "BREAK" {
			continue
		}

		k, err := namedKey(name)
		if err != nil {
			t.Fatal(err)
		}

		if _, err := webDriverKey(k); err != nil {
			missing = append(missing, name)
		}
	}

	if got := strings.Join(missing, " "); got != "DO F13 F14 F17 F18 F19 F20 HELP" {
		t.Errorf("no WebDriver key for %s", got)
	}

	k, _ := namedKey("CTRL/Z")

	acts, err := pressActions(k)
	if err != nil {
		t.Fatal(err)
	}

	want := []keyAction{{"keyDown", "\uE009"}, {"keyDown", "z"}, {"keyUp", "z"}, {"keyUp", "\uE009"}}
	if !reflect.DeepEqual(acts, want) {
		t.Errorf("CTRL/Z is %q", acts)
	}

	k, _ = namedKey("KP7")
	if r, _ := webDriverKey(k); r != '\uE021' {
		t.Errorf("KP7 is %U", r)
	}

	acts, _ = pressActions(charKey('A'))

	want = []keyAction{{"keyDown", "\uE008"}, {"keyDown", "A"}, {"keyUp", "A"}, {"keyUp", "\uE008"}}
	if !reflect.DeepEqual(acts, want) {
		t.Errorf("A is %q", acts)
	}

	// A shifted character on the digit row is its digit, Shift held
	// (webDriverKey): $ is Shift and 4.
	acts, _ = pressActions(charKey('$'))

	want = []keyAction{{"keyDown", "\uE008"}, {"keyDown", "4"}, {"keyUp", "4"}, {"keyUp", "\uE008"}}
	if !reflect.DeepEqual(acts, want) {
		t.Errorf("$ is %q", acts)
	}

	// With Ctrl, it is the character itself: CTRL/@ is Ctrl, Shift, @.
	k, _ = namedKey("CTRL/@")
	if r, _ := webDriverKey(k); r != '@' {
		t.Errorf("CTRL/@ is %U", r)
	}

	// PF2, the keypad's =, is F2 (webDriverKey).
	k, _ = namedKey("PF2")
	if r, _ := webDriverKey(k); r != '\uE032' {
		t.Errorf("PF2 is %U", r)
	}
}

// TestSafariRefusalKept: once Safari has refused a session, a later
// start in the process fails at once with that refusal, without trying
// Safari again. (Not parallel: it sets the package's refusal, and the
// tests that start Safari are parallel, so they run after it.)
func TestSafariRefusalKept(t *testing.T) {
	if _, err := FindSafariDriver(); err != nil {
		t.Skip(err)
	}

	refused := &WebDriverError{Command: "POST /session", Code: "session not created", Message: "timed out"}
	refuse(refused)

	t.Cleanup(func() { refuse(nil) })

	start := time.Now()

	_, err := StartSafari(Options{})
	if !errors.Is(err, refused) || !strings.Contains(err.Error(), "an earlier session in this run was refused") {
		t.Errorf("the error: %v", err)
	}

	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("the start took %s", took)
	}
}

