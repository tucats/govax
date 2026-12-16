package uaf

import "time"

// The rules a new password the user chooses must meet (docs/planning/
// PHASE-153 - password expiration.md, Decision 5). SET PASSWORD and the
// change a login forces on an expired password both apply them, and each
// says a refusal its own way: SET PASSWORD as a message with a prefix
// ("%SET-F-INVPWDLEN, ..."), the login as the same words capitalized with
// none. So the rules return a Refusal, the reason only, and leave the
// words to the caller.
//
// There are two checks, because SET PASSWORD checks the old password
// between them: CheckPasswordForm (the length, then the characters), which
// needs only the typed text, and CheckPasswordReuse (not the password the
// account has now, then not one in its history list), which needs the
// record. A password AUTHORIZE gives meets none of these rules: AUTHORIZE
// only warns of one shorter than the minimum (PWDLESSMIN).

// Refusal is why a new password was refused; RefusedNone that it wasn't.
type Refusal int

// The refusals, each named for the VMS condition that says it.
const (
	RefusedNone         Refusal = iota
	RefusedLength               // INVPWDLEN: shorter than the account's minimum, or longer than 32
	RefusedSyntax               // PWDSYNTAX: a character other than a letter, digit, "$", or "_"
	RefusedNotDifferent         // PWDNOTDIF: the password the account has now
	RefusedInHistory            // PWDINHIS: one in the account's history list
	RefusedInDictionary         // PWDINDIC: in the password dictionary (dictionary.go)
	RefusedWeak                 // PWDWEAK: the username, or made from it (dictionary.go)
)

// MaxPasswordLength is the longest password VMS takes.
const MaxPasswordLength = 32

// CheckPasswordForm checks a new password's length against the account's
// minimum and the maximum, then its characters. An empty password is
// refused whatever the minimum: SET PASSWORD gives a password, never takes
// one away (govax's choice for a minimum of 0, unconfirmed).
func (r *Record) CheckPasswordForm(password string) Refusal {
	text := normalPassword(password)

	if n := len(text); n == 0 || n < int(r.PasswordMinimum) || n > MaxPasswordLength {
		return RefusedLength
	}

	for _, ch := range text {
		if (ch < 'A' || ch > 'Z') && (ch < '0' || ch > '9') && ch != '$' && ch != '_' {
			return RefusedSyntax
		}
	}

	return RefusedNone
}

// CheckPasswordReuse checks that a new password is not the one the account
// has now, nor, unless the account has DISPWDHIS, one in its history list
// replaced within limits' age of now. Each check is a hash: about 24 ms
// apiece on a fast host. Last, unless the account has DISPWDDIC, it
// checks that the password isn't made from the username nor found in the
// dictionary (dictionary.go): after the checks the probes confirmed, so
// that their messages stand (where VMS made these checks is
// unconfirmed).
func (r *Record) CheckPasswordReuse(password string, now time.Time, limits HistoryLimits) Refusal {
	if r.Password != "" {
		if same, err := CheckPassword(r.Password, normalPassword(password)); err == nil && same {
			return RefusedNotDifferent
		}
	}

	if r.Flags&FlagDISPWDHIS == 0 && r.InHistory(password, now, limits) {
		return RefusedInHistory
	}

	if r.Flags&FlagDISPWDDIC == 0 {
		if TooEasy(r.Username, password) {
			return RefusedWeak
		}

		if InDictionary(password) {
			return RefusedInDictionary
		}
	}

	return RefusedNone
}

// ChangePassword is the change a user makes (SET PASSWORD, or the change
// a login forces): the password set and remembered in the history list,
// no longer pre-expired, and the PWD_EXPIRED flag cleared, since the user
// has now done what it asked.
func (r *Record) ChangePassword(password string, now time.Time, limits HistoryLimits) error {
	if err := r.SetPassword(password, now, PasswordChange{Remember: true, Limits: limits}); err != nil {
		return err
	}

	r.Flags &^= FlagPWD_EXPIRED

	return nil
}
