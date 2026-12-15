package main

import (
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/uaf"
)

// A multiuser system's console at boot (docs/planning/PHASE-185 -
// console logins.md, D.1, D.2, and D.10).
//
// A multiuser system's console, OPA0:, is one of two kinds, chosen by
// vax.console.logout.shutdown (dclshell's LogoutShutdownSetting):
//
//   - true: Phase 184's console, kept for testing and debugging. An
//     account is logged in at boot (--user's, else GOVAX_DEFAULT_USER's,
//     else SYSTEM), and its LOGOUT is the system's shutdown, so it must be
//     an account that can shut the system down (checkConsoleAccount).
//   - absent or false: a console like VMS's. Only --user's account, or
//     else GOVAX_DEFAULT_USER's, is logged in at boot; with neither, the
//     console waits for someone to press Return and log in. Its LOGOUT
//     logs the session out, and the system stays up.
//
// In both, vax.default.user is single-user govax's alone: a multiuser
// system's console logs no one in because a profile says so.
//
// The console has a terminal only when govax was started at one, in the
// foreground (consoleHasTerminal). With none, as when govax is started
// with nohup or by a service manager, the system runs as --headless runs
// it: nothing is logged in at the console, and --user, which would have
// no one to log in, is refused.

// consolePlan is what a multiuser system's console is at boot.
type consolePlan struct {
	// classic is Phase 184's console: vax.console.logout.shutdown true.
	classic bool

	// terminal is whether the console has a terminal: govax started at
	// one, in the foreground, without --headless.
	terminal bool

	// account is the account logged in at OPA0: at boot, in capitals, or
	// "" for none.
	account string
}

// planConsole decides a multiuser system's console at boot from --user's
// value (user, "" when not given), GOVAX_DEFAULT_USER's (env),
// vax.console.logout.shutdown (classic), and whether the console has a
// terminal. --user with no terminal is an error: there is no one at the
// console to be logged in. GOVAX_DEFAULT_USER is ignored then, since a
// variable set in a shell's profile mustn't keep a server from starting.
func planConsole(user, env string, classic, terminal bool) (consolePlan, error) {
	p := consolePlan{classic: classic, terminal: terminal}

	user = strings.ToUpper(strings.TrimSpace(user))
	env = strings.ToUpper(strings.TrimSpace(env))

	if !terminal {
		if user != "" {
			return p, fmt.Errorf("--user logs %s in at the console, but the console has no terminal "+
				"(govax isn't in the foreground at one, or --headless was given)", user)
		}

		return p, nil
	}

	switch {
	case user != "":
		p.account = user
	case env != "":
		p.account = env
	case classic:
		p.account = uaf.SystemRecord().Username
	}

	return p, nil
}

// bootAccount is the account the console logs in at boot. Until the
// console's login dialog comes (the phase's subtask 5), a console that
// has a terminal and no account to log in logs SYSTEM in, as before.
func (p consolePlan) bootAccount() string {
	if p.account == "" && p.terminal {
		return uaf.SystemRecord().Username
	}

	return p.account
}

// consoleHasTerminal reports whether a multiuser system's console has a
// terminal: govax's standard input and output are both terminals, and
// govax is in the foreground at the input's (foregroundTerminal). given
// is whether the caller supplied its own input (a test's), which is never
// a terminal; isTerminal is golang.org/x/term's test, passed in so that a
// test can stand in for it.
func consoleHasTerminal(given bool, inFd, outFd int, isTerminal func(int) bool) bool {
	return !given && isTerminal(inFd) && isTerminal(outFd) && foregroundTerminal(inFd)
}
