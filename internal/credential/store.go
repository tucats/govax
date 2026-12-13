package credential

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"sync"
)

// keySize is the key's length in bytes: 32 bytes makes the cipher AES-256.
const keySize = 32

// ErrNotHeld is Use's error for an account the store holds no password
// for.
var ErrNotHeld = errors.New("no password is held for the account")

// ErrOpen is Use's error when a sealed password doesn't open: it was
// sealed under another key or for another account, or changed since.
var ErrOpen = errors.New("the account's password does not open")

// ErrForgotten is the error of Put and Use after Forget.
var ErrForgotten = errors.New("the passwords have been forgotten")

// Store holds passwords sealed under a key only it has. Its methods may be
// called from several goroutines at once.
type Store struct {
	mu sync.Mutex

	// aead seals and opens; nil after Forget. ("AEAD" is authenticated
	// encryption with associated data, the interface Go's GCM has.)
	aead cipher.AEAD

	// sealed maps an account's name, in capitals, to its password: GCM's
	// nonce followed by the ciphertext and its tag.
	sealed map[string][]byte
}

// New makes an empty store with a new random key.
func New() (*Store, error) {
	key := make([]byte, keySize)
	defer clear(key)

	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		return nil, fmt.Errorf("no random key for the passwords: %w", err)
	}

	return newWithKey(key)
}

// newWithKey makes an empty store sealing under key, which it doesn't
// keep: the cipher expands it into its own schedule. Tests use it to make
// two stores with known, different keys.
func newWithKey(key []byte) (*Store, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	return &Store{aead: aead, sealed: map[string][]byte{}}, nil
}

// accountKey is the store's name for an account: its user name in
// capitals, spaces trimmed, as VMS compares user names.
func accountKey(account string) string {
	return strings.ToUpper(strings.TrimSpace(account))
}

// Put seals password as the account's, replacing any it held, and clears
// password, which the caller gives up: its bytes are zeros when Put
// returns, whether or not it succeeded.
func (s *Store) Put(account string, password []byte) error {
	defer clear(password)

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.aead == nil {
		return ErrForgotten
	}

	name := accountKey(account)

	// GCM needs a nonce, a number used once, for each sealing; 12 random
	// bytes make a repeat under one key vanishingly unlikely. It is kept
	// in front of the ciphertext, since opening needs it and it isn't
	// secret.
	nonce := make([]byte, s.aead.NonceSize(), s.aead.NonceSize()+len(password)+s.aead.Overhead())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return fmt.Errorf("no nonce for %s's password: %w", name, err)
	}

	s.sealed[name] = s.aead.Seal(nonce, nonce, password, []byte(name))

	return nil
}

// Use opens the account's password into a buffer, calls fn with it, and
// clears the buffer when fn returns. fn must not keep the slice or copy
// it anywhere that outlives the call; it is all zeros afterwards.
func (s *Store) Use(account string, fn func(plain []byte)) error {
	name := accountKey(account)

	s.mu.Lock()

	if s.aead == nil {
		s.mu.Unlock()

		return ErrForgotten
	}

	box, ok := s.sealed[name]
	if !ok {
		s.mu.Unlock()

		return fmt.Errorf("%s: %w", name, ErrNotHeld)
	}

	nonceSize := s.aead.NonceSize()
	if len(box) < nonceSize {
		s.mu.Unlock()

		return fmt.Errorf("%s: %w", name, ErrOpen)
	}

	plain, err := s.aead.Open(nil, box[:nonceSize], box[nonceSize:], []byte(name))

	// The lock is let go before fn runs, so fn may itself use the store
	// (a dialog typing two accounts' passwords, say).
	s.mu.Unlock()

	if err != nil {
		return fmt.Errorf("%s: %w", name, ErrOpen)
	}

	defer clear(plain)

	fn(plain)

	return nil
}

// Has reports whether the store holds a password for the account.
func (s *Store) Has(account string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, ok := s.sealed[accountKey(account)]

	return ok
}

// Accounts lists the accounts the store holds passwords for, in capitals,
// sorted.
func (s *Store) Accounts() []string {
	s.mu.Lock()
	defer s.mu.Unlock()

	names := make([]string, 0, len(s.sealed))
	for name := range s.sealed {
		names = append(names, name)
	}

	sort.Strings(names)

	return names
}

// Forget drops every password, clearing the sealed bytes, and the cipher:
// the store can neither open nor seal again. Calling it twice is harmless.
func (s *Store) Forget() {
	s.mu.Lock()
	defer s.mu.Unlock()

	for name, box := range s.sealed {
		clear(box)
		delete(s.sealed, name)
	}

	s.aead = nil
}
