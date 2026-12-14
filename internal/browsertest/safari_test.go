package browsertest

import (
	"reflect"
	"strings"
	"testing"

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

	if r, _ := webDriverKey(charKey('A')); r != 'A' {
		t.Errorf("A is %U", r)
	}
}
