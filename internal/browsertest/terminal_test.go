package browsertest

import (
	"slices"
	"testing"

	"github.com/tucats/govax/internal/vtscreen"
)

// TestKeySteps: a script's bytes turned back into the keys a person
// presses, in the modes the host has set: text typed, each named key's
// code pressed as that key (the preferred name where several share a
// code), the keypad's codes as keypad keys in application mode and as
// digits in numeric mode.
func TestKeySteps(t *testing.T) {
	t.Parallel()

	modes := func(set string) vtscreen.Modes {
		s := vtscreen.New(80, 24)
		_, _ = s.Write([]byte(set))

		return s.Modes()
	}

	key := func(name string) keyStep { return keyStep{name: name} }
	text := func(s string) keyStep { return keyStep{text: s} }

	for _, c := range []struct {
		what  string
		modes vtscreen.Modes
		keys  string
		want  []keyStep
	}{
		{"a command", modes(""), "DIR\r", []keyStep{text("DIR"), key("RETURN")}},
		{"control keys", modes(""), "\x19\x7f\t\x1b\x08\n", []keyStep{key("CTRL/Y"), key("DELETE"), key("TAB"), key("ESCAPE"), key("BACKSPACE"), key("LINEFEED")}},
		{"PF1 and the arrows", modes(""), "\x1bOPx\x1b[A", []keyStep{key("PF1"), text("x"), key("UP")}},
		{"cursor keys mode", modes("\x1b[?1h\x1b="), "\x1bOA\x1bOD", []keyStep{key("UP"), key("LEFT")}},
		{"the keypad, application", modes("\x1b="), "\x1bOw\x1bOM\x1bOl", []keyStep{key("KP7"), key("ENTER"), key("KPCOMMA")}},
		{"the keypad, numeric", modes(""), "7,", []keyStep{text("7,")}},
		{"a function key", modes(""), "\x1b[17~", []keyStep{key("F6")}},
		{"newline mode's Return", modes("\x1b[20h"), "A\r\n", []keyStep{text("A"), key("RETURN")}},
	} {
		if got := keySteps([]byte(c.keys), c.modes); !slices.Equal(got, c.want) {
			t.Errorf("%s: %+v, want %+v", c.what, got, c.want)
		}
	}
}
