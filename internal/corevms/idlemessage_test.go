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

// TestIdleWarningMessage holds the warning to its time: a minute before
// the limit, half of a limit under two minutes, and its text to a
// terminal's 80 columns.
func TestIdleWarningMessage(t *testing.T) {
	t.Parallel()

	cases := []struct {
		limit, lead time.Duration
		want        string
	}{
		{15 * time.Minute, time.Minute, "%GOVAX-W-IDLEWARN, idle session closes in 1 minute - press any key to keep it"},
		{2 * time.Minute, time.Minute, "%GOVAX-W-IDLEWARN, idle session closes in 1 minute - press any key to keep it"},
		{time.Minute, 30 * time.Second, "%GOVAX-W-IDLEWARN, idle session closes in 30 seconds - press any key to keep it"},
	}

	for _, tc := range cases {
		lead := idleLead(tc.limit)
		if lead != tc.lead {
			t.Errorf("%v: warned %v before, want %v", tc.limit, lead, tc.lead)
		}

		got := idleWarningMessage(lead)
		if got != tc.want {
			t.Errorf("%v: %q, want %q", tc.limit, got, tc.want)
		}

		if len(got) > 80 {
			t.Errorf("%v: %d columns: %q", tc.limit, len(got), got)
		}
	}
}
