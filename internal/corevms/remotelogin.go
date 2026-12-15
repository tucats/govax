package corevms

import (
	"crypto/rand"
	"sync"
	"time"

	"github.com/tucats/govax/internal/uaf"
)

// A remote login's password check (docs/planning/PHASE-147 - SSH.md,
// Decision 4).
//
// An SSH client gives its username and password before any process
// exists, and the listener checks them on the connection's own goroutine,
// which may not touch the machine. So the check works on a copy of the
// authorization file that the listener reads itself, and is LOGINOUT's,
// as LoginRecord makes it, with what a remote login adds:
//
//   - an account with no password is refused: anyone could log in to it
//     from the network;
//   - an account with the AUTOLOGIN flag is refused: VMS lets it log in
//     only by automatic login, never with a username and password.
//
// The check reports which kind of refusal it is, for break-in detection,
// which counts a wrong password for an account against that account, and
// an unknown username against the client's address. The client is told
// none of this: every refusal looks the same to it.
//
// Every check costs the same: an unknown username's password, and a
// refused account's, are checked against a hash of a random password, so
// that the time a refusal takes doesn't tell a caller which usernames
// exist, or which accounts are disabled.

// RemoteCheck is CheckRemoteLogin's verdict.
type RemoteCheck int

const (
	// RemoteOK lets the login in.
	RemoteOK RemoteCheck = iota

	// RemoteWrongPassword is an account that exists, with a password,
	// given a wrong one.
	RemoteWrongPassword

	// RemoteUnknownUser is a username with no account.
	RemoteUnknownUser

	// RemoteRefused is an account that may not log in remotely whatever
	// the password: DISUSER, a CLI other than DCL, AUTOLOGIN, or no
	// password.
	RemoteRefused
)

// Failed reports whether the check is a failed login to count in the
// account (uaf.Record.LoginFailures), which its next interactive login
// reports: a wrong password, or an account refused whatever the
// password (VMS counted a DISUSER account's login with the right one,
// testdata/fit184's F03). An unknown username has no account to count
// it in.
func (c RemoteCheck) Failed() bool {
	return c == RemoteWrongPassword || c == RemoteRefused
}

// decoy is the hash an unknown username's password is checked against
// (see above), made when first needed.
var decoy = sync.OnceValue(func() string {
	hash, err := uaf.HashPassword(rand.Text()) // a password no one will give
	if err != nil {
		return ""
	}

	return hash
})

// CheckRemoteLogin checks username's password for a remote login, from
// f, a copy of the authorization file (see above), at now. username is
// as the account has it (uppercased). An expired account and one with
// PWD_EXPIRED are refused (LoginRecord); an expired password is let in,
// and changed at the session's terminal (docs/planning/PHASE-153 -
// password expiration.md, Decision 4).
func CheckRemoteLogin(f *uaf.File, username, password string, now time.Time) RemoteCheck {
	r, err := LoginRecord(f, username, now)
	if err != nil {
		_, _ = uaf.CheckPassword(decoy(), password)

		if _, ok := f.Find(username); !ok {
			return RemoteUnknownUser
		}

		return RemoteRefused
	}

	if !remoteAccount(r) {
		_, _ = uaf.CheckPassword(decoy(), password)

		return RemoteRefused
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

// remoteAccount reports whether r, an account LoginRecord lets log in,
// may log in remotely given its password: it must have one, and not be
// AUTOLOGIN (see above).
func remoteAccount(r uaf.Record) bool {
	return r.Password != "" && r.Flags&uaf.FlagAUTOLOGIN == 0
}

// RemoteLoginPossible reports whether any account in f could log in
// remotely at now, given its password. A multiuser system whose file has none
// can't be reached from the network until an account is given a
// password, which its startup says (the author's request, 2026-12-06).
func RemoteLoginPossible(f *uaf.File, now time.Time) bool {
	for _, a := range f.Accounts {
		if r, err := LoginRecord(f, a.Username, now); err == nil && remoteAccount(r) {
			return true
		}
	}

	return false
}
