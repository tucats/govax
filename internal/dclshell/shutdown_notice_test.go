package dclshell

import "testing"

// TestShutdownNotice is LOGOUT/SHUTDOWN's line, with no batch jobs, one,
// and several.
func TestShutdownNotice(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		users string
		jobs  int
		want  string
	}{
		{"1 user", 0, "Shutting down VMS and logging out 1 user"},
		{"3 users", 1, "Shutting down VMS, logging out 3 users, and ending 1 batch job"},
		{"3 users", 2, "Shutting down VMS, logging out 3 users, and ending 2 batch jobs"},
	} {
		if got := shutdownNotice(tc.users, tc.jobs); got != tc.want {
			t.Errorf("shutdownNotice(%q, %d) = %q, want %q", tc.users, tc.jobs, got, tc.want)
		}
	}
}
