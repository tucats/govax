package breakin

import (
	"strings"
	"testing"
)

// TestSafeUsername: a username is kept as printable ASCII, at most
// MaxUsername long and marked when cut, so that nothing a client sends
// before a login reaches a terminal or a log as a control (finding S1-6
// of docs/SECURITY.md's first audit), and nothing changed names an
// account. It is one word, its spaces replaced, so that an event's
// "for USER from ADDRESS" has one address (finding S6-1).
func TestSafeUsername(t *testing.T) {
	long := strings.Repeat("A", 40)

	for _, c := range []struct{ in, want string }{
		{"ALICE", "ALICE"},
		{"SYSTEM$1_X", "SYSTEM$1_X"},
		{"BOB FROM 10.9.9.9", "BOB?FROM?10.9.9.9"},
		{"X\nFORGED LINE", "X?FORGED?LINE"},
		{"X\x1b]0;T\x07\x1b[2J", "X?]0;T??[2J"},
		{"\xc3\xa9", "??"},
		{"\x7f", "?"},
		{long, strings.Repeat("A", MaxUsername) + "..."},
		{strings.Repeat("A", MaxUsername), strings.Repeat("A", MaxUsername)},
	} {
		if got := SafeUsername(c.in); got != c.want {
			t.Errorf("SafeUsername(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// TestCheckSafeUsername: Check's events, and the database's records,
// carry the safe username, and the try is an unknown username's.
func TestCheckSafeUsername(t *testing.T) {
	var events []string

	var tried string

	c, err := New(Config{
		Authenticate: func(username, _ string) Result {
			tried = username

			return UnknownUser
		},
		Event: func(text string) { events = append(events, text) },
		Delay: 1,
	})
	if err != nil {
		t.Fatal(err)
	}

	if c.Check("X\nFORGED\x1b[2J", "10.0.0.1", "pw") {
		t.Fatal("the try succeeded")
	}

	if tried != "X?FORGED?[2J" {
		t.Errorf("Authenticate was given %q", tried)
	}

	// A username that names another address: the event has one address,
	// the client's own, after its last word "from".
	if c.Check("X from 10.9.9.9", "10.0.0.1", "pw") {
		t.Fatal("the try succeeded")
	}

	if last := events[len(events)-1]; strings.Count(last, " from ") != 1 || !strings.Contains(last, " from 10.0.0.1") {
		t.Errorf("the event of a username with spaces: %q", last)
	}

	for _, e := range events {
		if strings.ContainsAny(e, "\n\x1b") {
			t.Errorf("an event holds a control character: %q", e)
		}
	}

	for _, r := range c.Records() {
		if strings.ContainsAny(r.Username, "\n\x1b") {
			t.Errorf("a record holds a control character: %q", r.Username)
		}
	}
}
