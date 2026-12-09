package corevms

import (
	"testing"
	"time"
)

// TestIdleMessage holds IDLE's text to its unit: minutes when the limit
// is a whole number of them, seconds otherwise, singular for one.
func TestIdleMessage(t *testing.T) {
	t.Parallel()

	cases := []struct {
		limit time.Duration
		want  string
	}{
		{30 * time.Minute, "%GOVAX-W-IDLE, no input for 30 minutes - connection closed"},
		{time.Minute, "%GOVAX-W-IDLE, no input for 1 minute - connection closed"},
		{90 * time.Second, "%GOVAX-W-IDLE, no input for 90 seconds - connection closed"},
		{time.Second, "%GOVAX-W-IDLE, no input for 1 second - connection closed"},
		{300 * time.Millisecond, "%GOVAX-W-IDLE, no input for 0 seconds - connection closed"},
	}

	for _, tc := range cases {
		if got := idleMessage(tc.limit); got != tc.want {
			t.Errorf("%v: %q, want %q", tc.limit, got, tc.want)
		}
	}
}
