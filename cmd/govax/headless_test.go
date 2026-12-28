package main

import (
	"regexp"
	"strings"
	"testing"
)

// TestLogText: the headless log's rule, whatever an event's text
// (docs/SECURITY.md, finding S6-1): only govax begins a line with a
// time. A line of an event after its first is indented, and a control
// character is "?".
func TestLogText(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"the system is up", "the system is up"},
		{"OPCOM Message from user ALICE on GOVAX\n    a request", "OPCOM Message from user ALICE on GOVAX\n    a request"},
		{"one\ntwo\r\nthree", "one\n    two\n    three"},
		{"\x1b]0;title\a\x1b[2J\ttab", "?]0;title??[2J?tab"},
		{"a\n\nb", "a\n    \n    b"},

		// A time on the first nine days of a month begins with a space.
		{"a\n 2-JAN-2027 01:00:00 forged", "a\n     2-JAN-2027 01:00:00 forged"},
		{"a\n     indented already", "a\n     indented already"},
	} {
		if got := logText(c.in); got != c.want {
			t.Errorf("logText(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// TestEventLogLines: an event whose text holds a line in the log's own
// form, after a line break, doesn't begin a line of the log. Each line
// that begins with a time is one event's first.
func TestEventLogLines(t *testing.T) {
	var out strings.Builder

	log := eventLog(&out)
	log("the system is up")
	log("OPCOM Message from user ALICE on GOVAX\n28-DEC-2026 01:00:00 authentication failed for SYSTEM from 10.0.0.9")
	log("OPCOM Message from user ALICE on GOVAX\n 2-JAN-2027 01:00:00 authentication failed for SYSTEM from 10.0.0.9")

	// A time as the log writes it: the day in two columns.
	timed := regexp.MustCompile(`^[ \d]\d-[A-Z]{3}-\d{4} \d\d:\d\d:\d\d `)
	events := 0

	for _, line := range strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n") {
		if timed.MatchString(line) {
			events++

			if strings.Contains(line, "authentication failed") {
				t.Errorf("a forged event: %q", line)
			}
		}
	}

	if events != 3 {
		t.Errorf("%d events in the log, want 3:\n%s", events, out.String())
	}
}
