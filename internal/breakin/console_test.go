package breakin

import "testing"

// The console's rules (docs/planning/PHASE-185 - console logins.md, D.5;
// testdata/opa185's E01 to E03), with ALICE's password "secret" and
// SYSTEM's "manager", SYSTEM the account the console never refuses.

// consoleChecker is a Checker whose console authenticator knows ALICE
// and SYSTEM, with SYSTEM exempt.
func consoleChecker(t *testing.T) *Checker {
	t.Helper()

	c, _ := newChecker(t, Config{
		Rules: Rules{Limit: 5},
		ConsoleAuthenticate: func(username, password string) Result {
			switch {
			case username == "SYSTEM" && password == "manager", username == "ALICE" && password == "secret":
				return OK
			case username == "SYSTEM" || username == "ALICE":
				return WrongPassword
			}

			return UnknownUser
		},
		ConsoleExempt: func(username string) bool { return username == "SYSTEM" },
	})

	return c
}

// TestConsoleOwnEvasion is E01: after six wrong passwords, ALICE's right
// one is refused at the console, and the refused try is counted (7).
func TestConsoleOwnEvasion(t *testing.T) {
	t.Parallel()

	c := consoleChecker(t)

	for range 6 {
		c.CheckConsole("ALICE", "_OPA0:", "wrong")
	}

	if c.CheckConsole("ALICE", "_OPA0:", "secret") {
		t.Error("ALICE's right password was let in under her evasion at the console")
	}

	if n := c.db.count(source{"_OPA0:", "ALICE"}); n != 7 {
		t.Errorf("%d failures counted, want 7 (the refused try among them)", n)
	}
}

// TestConsoleTerminalEvasion is E03: the console's source for unknown
// usernames, in evasion, refuses no account there.
func TestConsoleTerminalEvasion(t *testing.T) {
	t.Parallel()

	c := consoleChecker(t)

	for range 6 {
		c.CheckConsole("NOSUCH", "_OPA0:", "x")
	}

	if !c.db.refused("_OPA0:", "ALICE") {
		t.Fatal("six unknown usernames didn't put the console in evasion")
	}

	if !c.CheckConsole("ALICE", "_OPA0:", "secret") {
		t.Error("ALICE was refused at the console for the unknown usernames' evasion")
	}
}

// TestConsoleSystemExempt: SYSTEM, its own source in evasion at the
// console, still logs in there with its right password; a wrong one
// still fails.
func TestConsoleSystemExempt(t *testing.T) {
	t.Parallel()

	c := consoleChecker(t)

	for range 6 {
		c.CheckConsole("SYSTEM", "_OPA0:", "wrong")
	}

	if !c.db.refused("_OPA0:", "SYSTEM") {
		t.Fatal("SYSTEM's source isn't in evasion")
	}

	if !c.CheckConsole("SYSTEM", "_OPA0:", "manager") {
		t.Error("SYSTEM was refused at the console under evasion")
	}

	if c.CheckConsole("SYSTEM", "_OPA0:", "wrong") {
		t.Error("SYSTEM's wrong password was let in")
	}
}

// TestConsoleNetworkUnchanged: a listener's Check keeps its rules: an
// address in evasion refuses every username from it, SYSTEM's among them.
func TestConsoleNetworkUnchanged(t *testing.T) {
	t.Parallel()

	c := consoleChecker(t)

	for range 6 {
		c.Check("NOSUCH", "10.0.0.1", "x")
	}

	if c.Check("ALICE", "10.0.0.1", "secret") {
		t.Error("a listener let ALICE in from an address in evasion")
	}
}
