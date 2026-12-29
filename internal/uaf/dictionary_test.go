package uaf

import (
	"testing"
	"time"
)

// TestInDictionary: the listed words, a word with digits, "$", or "_"
// after it, and one character repeated are in the dictionary, compared
// as every password is (capitals, no blanks); a password made of no
// listed word is not.
func TestInDictionary(t *testing.T) {
	t.Parallel()

	for _, p := range []string{"password", "PASSWORD1", "pass word", "Summer2026", "welcome$", "qwerty", "123456",
		"aaaaaa", "000000", "SYSTEM", "manager", "field", "vax", "letmein_"} {
		if !InDictionary(p) {
			t.Errorf("InDictionary(%q) = false", p)
		}
	}

	for _, p := range []string{"K7Q2ZX9W", "BLUEHORSESTAPLE", "839201", "VAX11780X", "2PASSWORD", "MY_PASSWORD"} {
		if InDictionary(p) {
			t.Errorf("InDictionary(%q) = true", p)
		}
	}
}

// TestTooEasy: a password that has the username in it, or is the
// username backwards. T211's three and Q211's three are the ones that
// VMS 7.1 refused, and 112QVN4WZ8 the one that it took (testdata/tty211's
// P01, P03, and P04; testdata/pwd211's Q03 to Q06).
func TestTooEasy(t *testing.T) {
	t.Parallel()

	for _, p := range []string{"alice", "ALICE2026", "alice_", "ecila", "ALICEINWONDER", "MALICE", "WONDERALICE"} {
		if !TooEasy("ALICE", p) {
			t.Errorf("TooEasy(ALICE, %q) = false", p)
		}
	}

	for _, p := range []string{"T211N4WZ8P", "t211k7qx2m", "T211T211"} {
		if !TooEasy("T211", p) {
			t.Errorf("TooEasy(T211, %q) = false", p)
		}
	}

	for _, p := range []string{"Q211VN4WZ8", "VN4Q211WZ8", "vn4wz8q211"} {
		if !TooEasy("Q211", p) {
			t.Errorf("TooEasy(Q211, %q) = false", p)
		}
	}

	if TooEasy("Q211", "112QVN4WZ8") {
		t.Error("TooEasy(Q211, 112QVN4WZ8) = true: VMS took it")
	}

	for _, p := range []string{"K7Q2ZX9W", "ALIC", "ECILA9", "AL1CE"} {
		if TooEasy("ALICE", p) {
			t.Errorf("TooEasy(ALICE, %q) = true", p)
		}
	}

	if TooEasy("", "anything") {
		t.Error("no username made every password too easy")
	}
}

// TestCheckPasswordDictionary: CheckPasswordGuess refuses a password made
// from the username (PWDWEAK) or found in the dictionary (PWDINDIC),
// unless the account has DISPWDDIC (docs/SECURITY.md, finding S1-9), and
// CheckPasswordReuse no longer asks either.
func TestCheckPasswordDictionary(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	r := &Record{Username: "ALICE"}

	cases := map[string]Refusal{
		"alice99":   RefusedWeak,
		"password1": RefusedInDictionary,
		"K7Q2ZX9W":  RefusedNone,
	}

	for p, want := range cases {
		if got := r.CheckPasswordGuess(p); got != want {
			t.Errorf("CheckPasswordGuess(%q) = %v, want %v", p, got, want)
		}

		if got := r.CheckPasswordReuse(p, now, HistoryLimits{}); got != RefusedNone {
			t.Errorf("CheckPasswordReuse(%q) = %v, want none: the guess is another check's", p, got)
		}
	}

	r.Flags |= FlagDISPWDDIC

	for p := range cases {
		if got := r.CheckPasswordGuess(p); got != RefusedNone {
			t.Errorf("with DISPWDDIC, CheckPasswordGuess(%q) = %v, want none", p, got)
		}
	}
}
