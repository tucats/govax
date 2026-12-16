package main

import (
	"strings"
	"testing"
	"time"
)

// TestStartWarnings: a system that listens is warned of no idle limit
// and of a host open to remote users; one with the console alone, or
// with both set safely, is warned of nothing (docs/SECURITY.md, finding
// S1-10).
func TestStartWarnings(t *testing.T) {
	t.Parallel()

	cases := []struct {
		listening bool
		idle      time.Duration
		host      bool
		want      []string
	}{
		{listening: true, want: []string{"NOIDLE"}},
		{listening: true, idle: time.Minute, host: true, want: []string{"HOSTOPEN"}},
		{listening: true, host: true, want: []string{"NOIDLE", "HOSTOPEN"}},
		{listening: true, idle: 15 * time.Minute},
		{listening: false, host: true},
	}

	for _, c := range cases {
		got := startWarnings(c.listening, c.idle, c.host)
		if len(got) != len(c.want) {
			t.Errorf("startWarnings(%v, %v, %v) = %q, want %v", c.listening, c.idle, c.host, got, c.want)

			continue
		}

		for i, w := range c.want {
			if !strings.HasPrefix(got[i], "%GOVAX-W-"+w+", ") {
				t.Errorf("startWarnings(%v, %v, %v)[%d] = %q, want %s", c.listening, c.idle, c.host, i, got[i], w)
			}
		}
	}
}
