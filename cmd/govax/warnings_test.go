package main

import (
	"strings"
	"testing"
	"time"
)

// TestStartWarnings: a system that listens is warned of no idle limit,
// of a host open to remote users, and of Go's error text in every
// user's messages; one with the console alone, or with each set safely,
// is warned of nothing (docs/SECURITY.md, findings S1-10 and S6-5).
func TestStartWarnings(t *testing.T) {
	t.Parallel()

	cases := []struct {
		listening bool
		idle      time.Duration
		host      bool
		cause     bool
		want      []string
	}{
		{listening: true, want: []string{"NOIDLE"}},
		{listening: true, idle: time.Minute, host: true, want: []string{"HOSTOPEN"}},
		{listening: true, host: true, want: []string{"NOIDLE", "HOSTOPEN"}},
		{listening: true, idle: 15 * time.Minute},
		{listening: false, host: true},
		{listening: true, idle: time.Minute, cause: true, want: []string{"CAUSEOPEN"}},
		{listening: true, host: true, cause: true, want: []string{"NOIDLE", "HOSTOPEN", "CAUSEOPEN"}},
		{listening: false, cause: true},
	}

	for _, c := range cases {
		got := startWarnings(c.listening, c.idle, c.host, c.cause)
		if len(got) != len(c.want) {
			t.Errorf("startWarnings(%v, %v, %v, %v) = %q, want %v", c.listening, c.idle, c.host, c.cause, got, c.want)

			continue
		}

		for i, w := range c.want {
			if !strings.HasPrefix(got[i], "%GOVAX-W-"+w+", ") {
				t.Errorf("startWarnings(%v, %v, %v, %v)[%d] = %q, want %s", c.listening, c.idle, c.host, c.cause, i, got[i], w)
			}
		}
	}
}
