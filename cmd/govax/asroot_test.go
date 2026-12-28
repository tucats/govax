package main

import (
	"errors"
	"strings"
	"testing"
)

// TestCheckRunAsRoot: a multiuser system refuses the host's root account
// unless --allow-root insists; single-user govax, and any other account,
// are never refused (docs/SECURITY.md, findings S1-13 and S6-7).
func TestCheckRunAsRoot(t *testing.T) {
	t.Parallel()

	cases := []struct {
		set   bool
		root  bool
		allow bool
		want  error
	}{
		{set: true, root: true, want: errRunAsRoot},
		{set: true, root: true, allow: true},
		{set: true},
		{set: false, root: true},
	}

	for _, c := range cases {
		if got := checkRunAsRoot(c.set, c.root, c.allow); !errors.Is(got, c.want) {
			t.Errorf("checkRunAsRoot(%v, %v, %v) = %v, want %v", c.set, c.root, c.allow, got, c.want)
		}
	}

	// The refusal names the account as this host does.
	if !strings.Contains(errRunAsRoot.Error(), "won't run as "+rootAccount+":") {
		t.Errorf("the refusal: %v", errRunAsRoot)
	}
}
