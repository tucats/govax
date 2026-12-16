package main

import (
	"errors"
	"testing"
)

// TestCheckRunAsRoot: a multiuser system refuses root's user id unless
// --allow-root insists; single-user govax, and a host with no user ids
// (-1), are never refused (docs/SECURITY.md, finding S1-13).
func TestCheckRunAsRoot(t *testing.T) {
	t.Parallel()

	cases := []struct {
		set   bool
		euid  int
		allow bool
		want  error
	}{
		{set: true, euid: 0, want: errRunAsRoot},
		{set: true, euid: 0, allow: true},
		{set: true, euid: 501},
		{set: true, euid: -1},
		{set: false, euid: 0},
	}

	for _, c := range cases {
		if got := checkRunAsRoot(c.set, c.euid, c.allow); !errors.Is(got, c.want) {
			t.Errorf("checkRunAsRoot(%v, %d, %v) = %v, want %v", c.set, c.euid, c.allow, got, c.want)
		}
	}
}
