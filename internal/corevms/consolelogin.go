package corevms

import (
	"time"

	"github.com/tucats/govax/internal/uaf"
)

// A login's check at the console's dialog (docs/planning/PHASE-185 -
// console logins.md, D.6 and D.7).
//
// The console's dialog checks a username and password as a remote
// login's are checked (CheckRemoteLogin), on its own goroutine, against
// a copy of the authorization file, but by the console's rules:
//
//   - The SYSTEM account logs in even with DISUSER set
//     (ConsoleLoginRecord).
//   - An account with no password (an open account) logs in without one:
//     the dialog doesn't ask for it (ConsoleNeedsPassword), as VMS's
//     didn't (the Guide to System Security, 3.3; testdata/opa185's N01).
//     A fresh govax's SYSTEM is such an account.
//
// A refusal is reported as a remote one is, for break-in detection, and
// every check costs the same, as a remote one's does.

// CheckConsoleLogin checks username's password for a login at the
// console, from f, a copy of the authorization file, at now (see above).
// username is as the account has it (uppercased).
func CheckConsoleLogin(f *uaf.File, username, password string, now time.Time) RemoteCheck {
	r, err := ConsoleLoginRecord(f, username, now)
	if err != nil {
		_, _ = uaf.CheckPassword(decoy(), password)

		if _, ok := f.Find(username); !ok {
			return RemoteUnknownUser
		}

		return RemoteRefused
	}

	// AUTOLOGIN's accounts log in only by automatic login, never with a
	// username, at a console as anywhere.
	if r.Flags&uaf.FlagAUTOLOGIN != 0 {
		_, _ = uaf.CheckPassword(decoy(), password)

		return RemoteRefused
	}

	if r.Password == "" {
		_, _ = uaf.CheckPassword(decoy(), password)

		return RemoteOK
	}

	ok, err := uaf.CheckPassword(r.Password, password)

	switch {
	case err != nil:
		return RemoteRefused
	case !ok:
		return RemoteWrongPassword
	}

	return RemoteOK
}

// ConsoleNeedsPassword reports whether the console's dialog asks
// username its password: every username but an open account's, an
// unknown one among them, so that the dialog doesn't tell which accounts
// exist (see above).
func ConsoleNeedsPassword(f *uaf.File, username string) bool {
	r, ok := f.Find(username)

	return !ok || r.Password != ""
}
