package main

import (
	"strings"
	"testing"
)

// TestPlanConsole: who is logged in at a multiuser system's console at
// boot (docs/planning/PHASE-185 - console logins.md, D.1, D.2, D.10):
// --user's account, else GOVAX_DEFAULT_USER's, else none, or SYSTEM in
// Phase 184's console; with no terminal, none, and --user refused.
func TestPlanConsole(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name      string
		user, env string
		classic   bool
		terminal  bool
		account   string
		boot      string
		want      string // a refusal's text
	}{
		{name: "nothing given", terminal: true, account: "", boot: "SYSTEM"},
		{name: "--user", user: "smith", terminal: true, account: "SMITH", boot: "SMITH"},
		{name: "the variable", env: " jones ", terminal: true, account: "JONES", boot: "JONES"},
		{name: "--user wins", user: "smith", env: "jones", terminal: true, account: "SMITH", boot: "SMITH"},
		{name: "classic", classic: true, terminal: true, account: "SYSTEM", boot: "SYSTEM"},
		{name: "classic, --user", classic: true, user: "smith", terminal: true, account: "SMITH", boot: "SMITH"},
		{name: "classic, the variable", classic: true, env: "jones", terminal: true, account: "JONES", boot: "JONES"},
		{name: "no terminal", account: "", boot: ""},
		{name: "no terminal, the variable", env: "jones", account: "", boot: ""},
		{name: "no terminal, classic", classic: true, account: "", boot: ""},
		{name: "no terminal, --user", user: "smith", want: "--user logs SMITH in at the console, but the console has no terminal"},
	} {
		p, err := planConsole(tc.user, tc.env, tc.classic, tc.terminal)

		switch {
		case tc.want != "":
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("%s: %v; want %q", tc.name, err, tc.want)
			}
		case err != nil:
			t.Errorf("%s: %v", tc.name, err)
		case p.account != tc.account || p.bootAccount() != tc.boot || p.classic != tc.classic || p.terminal != tc.terminal:
			t.Errorf("%s: %+v, boot %q; want account %q, boot %q", tc.name, p, p.bootAccount(), tc.account, tc.boot)
		}
	}
}

// TestConsoleHasTerminal: a test's own input is never the console's
// terminal, and neither is input or output that isn't one.
func TestConsoleHasTerminal(t *testing.T) {
	t.Parallel()

	yes := func(int) bool { return true }
	inOnly := func(fd int) bool { return fd == 0 }

	if consoleHasTerminal(true, 0, 1, yes) {
		t.Error("a test's input was taken as a terminal")
	}

	if consoleHasTerminal(false, 0, 1, func(int) bool { return false }) {
		t.Error("no terminal was taken as one")
	}

	if consoleHasTerminal(false, 0, 1, inOnly) {
		t.Error("output that isn't a terminal was taken as one")
	}
}
