package credential

import (
	"bytes"
	"errors"
	"go/parser"
	"go/token"
	"io"
	"os"
	"strconv"
	"strings"
	"testing"
)

// zero reports whether every byte of b is zero.
func zero(b []byte) bool {
	for _, c := range b {
		if c != 0 {
			return false
		}
	}

	return true
}

// newStore is New, failing the test on an error.
func newStore(t *testing.T) *Store {
	t.Helper()

	s, err := New()
	if err != nil {
		t.Fatal(err)
	}

	return s
}

// opened is the account's password as Use gives it, copied out (which only
// a test does).
func opened(t *testing.T, s *Store, account string) (string, error) {
	t.Helper()

	var got string

	err := s.Use(account, func(plain []byte) { got = string(plain) })

	return got, err
}

// TestSealing: a password put is the one used, and what the store keeps
// isn't it: the sealed bytes hold no copy of the plain text, and the same
// password sealed twice seals differently (a new nonce each time).
func TestSealing(t *testing.T) {
	t.Parallel()

	s := newStore(t)

	if err := s.Put("system", []byte("MANAGER-177")); err != nil {
		t.Fatal(err)
	}

	got, err := opened(t, s, "SYSTEM")
	if err != nil || got != "MANAGER-177" {
		t.Fatalf("Use(SYSTEM): %q, %v; want MANAGER-177", got, err)
	}

	first := bytes.Clone(s.sealed["SYSTEM"])
	if bytes.Contains(first, []byte("MANAGER")) {
		t.Error("the sealed password holds its plain text")
	}

	if err := s.Put(" System ", []byte("MANAGER-177")); err != nil {
		t.Fatal(err)
	}

	if bytes.Equal(first, s.sealed["SYSTEM"]) {
		t.Error("the password sealed twice sealed alike")
	}

	if got := s.Accounts(); len(got) != 1 || got[0] != "SYSTEM" {
		t.Errorf("Accounts: %q, want [SYSTEM]", got)
	}

	if !s.Has("system") || s.Has("TESTER") {
		t.Errorf("Has(system) %v, Has(TESTER) %v; want true, false", s.Has("system"), s.Has("TESTER"))
	}
}

// TestPutClears: Put clears the bytes it is given, and does even when it
// fails.
func TestPutClears(t *testing.T) {
	t.Parallel()

	s := newStore(t)

	password := []byte("SECRET")
	if err := s.Put("TESTER", password); err != nil {
		t.Fatal(err)
	}

	if !zero(password) {
		t.Errorf("Put left %q", password)
	}

	s.Forget()

	password = []byte("SECRET")
	if err := s.Put("TESTER", password); !errors.Is(err, ErrForgotten) {
		t.Errorf("Put after Forget: %v, want ErrForgotten", err)
	}

	if !zero(password) {
		t.Errorf("the failed Put left %q", password)
	}
}

// TestUseClears: the buffer Use gives its function is zeros once the
// function returns, and once it panics.
func TestUseClears(t *testing.T) {
	t.Parallel()

	s := newStore(t)
	if err := s.Put("SYSTEM", []byte("MANAGER")); err != nil {
		t.Fatal(err)
	}

	var kept []byte

	if err := s.Use("SYSTEM", func(plain []byte) {
		if string(plain) != "MANAGER" {
			t.Errorf("Use gave %q, want MANAGER", plain)
		}

		kept = plain
	}); err != nil {
		t.Fatal(err)
	}

	if len(kept) != len("MANAGER") || !zero(kept) {
		t.Errorf("after Use the buffer is %q", kept)
	}

	kept = nil

	func() {
		defer func() { _ = recover() }()

		_ = s.Use("SYSTEM", func(plain []byte) {
			kept = plain

			panic("the dialog failed")
		})
	}()

	if len(kept) != len("MANAGER") || !zero(kept) {
		t.Errorf("after a panic the buffer is %q", kept)
	}

	// The function may use the store itself: the lock isn't held.
	if err := s.Use("SYSTEM", func([]byte) {
		if got, err := opened(t, s, "SYSTEM"); err != nil || got != "MANAGER" {
			t.Errorf("Use within Use: %q, %v", got, err)
		}
	}); err != nil {
		t.Fatal(err)
	}
}

// TestWrongKey: a password sealed under one key doesn't open under
// another, nor as another account's, nor once a byte of it has changed.
func TestWrongKey(t *testing.T) {
	t.Parallel()

	keyA := bytes.Repeat([]byte{0xA5}, keySize)
	keyB := bytes.Repeat([]byte{0x5A}, keySize)

	a, err := newWithKey(keyA)
	if err != nil {
		t.Fatal(err)
	}

	b, err := newWithKey(keyB)
	if err != nil {
		t.Fatal(err)
	}

	if err := a.Put("SYSTEM", []byte("MANAGER")); err != nil {
		t.Fatal(err)
	}

	box := a.sealed["SYSTEM"]

	called := false
	use := func(s *Store, account string) error {
		return s.Use(account, func([]byte) { called = true })
	}

	b.sealed["SYSTEM"] = bytes.Clone(box)
	if err := use(b, "SYSTEM"); !errors.Is(err, ErrOpen) {
		t.Errorf("another key: %v, want ErrOpen", err)
	}

	a.sealed["TESTER"] = bytes.Clone(box)
	if err := use(a, "TESTER"); !errors.Is(err, ErrOpen) {
		t.Errorf("another account: %v, want ErrOpen", err)
	}

	changed := bytes.Clone(box)
	changed[len(changed)-1] ^= 1
	a.sealed["SYSTEM"] = changed

	if err := use(a, "SYSTEM"); !errors.Is(err, ErrOpen) {
		t.Errorf("a changed byte: %v, want ErrOpen", err)
	}

	a.sealed["SYSTEM"] = box[:3]
	if err := use(a, "SYSTEM"); !errors.Is(err, ErrOpen) {
		t.Errorf("a short box: %v, want ErrOpen", err)
	}

	if called {
		t.Error("Use called its function with a password that didn't open")
	}
}

// TestNotHeldAndForget: Use of an account not held is ErrNotHeld; after
// Forget nothing is held, the sealed bytes are cleared, and Use is
// ErrForgotten.
func TestNotHeldAndForget(t *testing.T) {
	t.Parallel()

	s := newStore(t)

	if _, err := opened(t, s, "SYSTEM"); !errors.Is(err, ErrNotHeld) {
		t.Errorf("an account not held: %v, want ErrNotHeld", err)
	}

	if err := s.Put("SYSTEM", []byte("MANAGER")); err != nil {
		t.Fatal(err)
	}

	box := s.sealed["SYSTEM"]

	s.Forget()
	s.Forget()

	if !zero(box) {
		t.Error("Forget left the sealed bytes")
	}

	if s.Has("SYSTEM") || len(s.Accounts()) != 0 {
		t.Error("Forget left an account")
	}

	if _, err := opened(t, s, "SYSTEM"); !errors.Is(err, ErrForgotten) {
		t.Errorf("Use after Forget: %v, want ErrForgotten", err)
	}
}

// fakeTerminal answers from a list and records what was written to it.
type fakeTerminal struct {
	bytes.Buffer

	terminal bool
	answers  []string
	given    [][]byte
}

func (f *fakeTerminal) IsTerminal() bool { return f.terminal }

func (f *fakeTerminal) ReadPassword() ([]byte, error) {
	if len(f.answers) == 0 {
		return nil, io.EOF
	}

	b := []byte(f.answers[0])
	f.answers = f.answers[1:]
	f.given = append(f.given, b)

	return b, nil
}

// TestAsk: each account is asked once, in order, an account held not at
// all; the answers are sealed and the slices read cleared.
func TestAsk(t *testing.T) {
	t.Parallel()

	s := newStore(t)
	if err := s.Put("C177", []byte("MADE-UP")); err != nil {
		t.Fatal(err)
	}

	term := &fakeTerminal{terminal: true, answers: []string{"MANAGER", "TESTPW"}}

	if err := Ask(s, "simh", []string{"system", "C177", "TESTER", "SYSTEM"}, term); err != nil {
		t.Fatal(err)
	}

	want := "Password for SYSTEM on simh: \nPassword for TESTER on simh: \n"
	if term.String() != want {
		t.Errorf("the terminal got %q, want %q", term.String(), want)
	}

	for account, password := range map[string]string{"SYSTEM": "MANAGER", "TESTER": "TESTPW", "C177": "MADE-UP"} {
		if got, err := opened(t, s, account); err != nil || got != password {
			t.Errorf("%s: %q, %v; want %q", account, got, err, password)
		}
	}

	for _, b := range term.given {
		if !zero(b) {
			t.Errorf("an answer was left as %q", b)
		}
	}

	// Asked again, every account is held: nothing is written, even at
	// no terminal.
	none := &fakeTerminal{}
	if err := Ask(s, "simh", []string{"SYSTEM", "TESTER"}, none); err != nil || none.Len() != 0 {
		t.Errorf("asking for held accounts: %v, %q", err, none.String())
	}
}

// TestAskNoTerminal: with no one at a terminal, nothing is asked and the
// run is refused, the accounts named.
func TestAskNoTerminal(t *testing.T) {
	t.Parallel()

	cases := []struct {
		accounts []string
		want     string
	}{
		{[]string{"system"}, "the run logs in as SYSTEM and no one is at a terminal to give its password"},
		{[]string{"SYSTEM", "TESTER"}, "the run logs in as SYSTEM and TESTER and no one is at a terminal to give their passwords"},
		{[]string{"SYSTEM", "TESTER", "C177"}, "the run logs in as SYSTEM, TESTER, and C177 and no one is at a terminal to give their passwords"},
	}

	for _, c := range cases {
		term := &fakeTerminal{answers: []string{"X"}}

		err := Ask(newStore(t), "simh", c.accounts, term)

		var refused *NoTerminalError
		if !errors.As(err, &refused) {
			t.Fatalf("%q: %v, want a NoTerminalError", c.accounts, err)
		}

		if err.Error() != c.want || refused.Connection != "simh" {
			t.Errorf("%q: %q on %q, want %q", c.accounts, err, refused.Connection, c.want)
		}

		if term.Len() != 0 || len(term.answers) != 1 {
			t.Errorf("%q: the terminal was asked (%q)", c.accounts, term.String())
		}
	}

	if err := Ask(newStore(t), "simh", nil, &fakeTerminal{}); err != nil {
		t.Errorf("a run logging in as no one: %v", err)
	}
}

// TestAskEnd: an answer that can't be read ends the asking, the prompt's
// line ended, and the accounts asked before it are kept.
func TestAskEnd(t *testing.T) {
	t.Parallel()

	s := newStore(t)
	term := &fakeTerminal{terminal: true, answers: []string{"MANAGER"}}

	err := Ask(s, "simh", []string{"SYSTEM", "TESTER"}, term)
	if !errors.Is(err, io.EOF) || !strings.Contains(err.Error(), "TESTER") {
		t.Fatalf("Ask: %v, want the end of input for TESTER", err)
	}

	if want := "Password for SYSTEM on simh: \nPassword for TESTER on simh: \n"; term.String() != want {
		t.Errorf("the terminal got %q, want %q", term.String(), want)
	}

	if !s.Has("SYSTEM") || s.Has("TESTER") {
		t.Error("the accounts held aren't SYSTEM alone")
	}
}

// TestLeaf: the package imports nothing of govax's.
func TestLeaf(t *testing.T) {
	t.Parallel()

	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}

	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}

		f, err := parser.ParseFile(token.NewFileSet(), e.Name(), nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}

		for _, imp := range f.Imports {
			if p, _ := strconv.Unquote(imp.Path.Value); strings.HasPrefix(p, "github.com/tucats/govax/") {
				t.Errorf("%s imports %s", e.Name(), p)
			}
		}
	}
}
