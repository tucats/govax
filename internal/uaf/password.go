package uaf

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Passwords (the phase doc's Decision 4).
//
// A password is never kept, only a hash of it: a value from which the
// password can't be worked out, but which the same password always gives
// again. VMS's SYSUAF.DAT keeps a hash of its own (Purdy's polynomial);
// govax keeps Argon2id's (RFC 9106), a hash made to be slow and to need
// much memory, so that guessing passwords from a stolen file is costly.
// Each hash has a random salt, so two accounts with one password have
// different hashes.
//
// The hash is kept as a "PHC string", which names its own parameters:
//
//	$argon2id$v=19$m=65536,t=3,p=4$<salt>$<hash>
//
// (m the memory in KiB, t the passes, p the lanes; salt and hash in
// base64 without padding). So the parameters can be raised later and old
// hashes still checked with the ones they were made with.

// The parameters new hashes are made with: RFC 9106's second recommended
// option (64 MiB, 3 passes), 4 lanes, a 16-byte salt and a 32-byte hash.
const (
	hashMemory  = 64 * 1024
	hashPasses  = 3
	hashLanes   = 4
	saltLength  = 16
	hashLength  = 32
	hashVariant = "argon2id"
)

// ErrBadHash is CheckPassword's error for a stored hash it can't read.
var ErrBadHash = errors.New("the stored password hash is not an Argon2id PHC string")

// HashPassword returns password's hash, as a Record's Password field
// keeps it. VMS's passwords aren't case-sensitive (AUTHORIZE and LOGINOUT
// uppercase them), so neither are govax's: the hash is of the uppercased
// password, with its blanks removed (normalPassword).
func HashPassword(password string) (string, error) {
	salt := make([]byte, saltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}

	return hashWith(password, salt, defaultParams), nil
}

// CheckPassword reports whether password is the one hash was made from.
// An empty hash is an account with no password, which no password
// matches: logging in with --user asks for none, and a later remote login
// will refuse such an account.
func CheckPassword(hash, password string) (bool, error) {
	if hash == "" {
		return false, nil
	}

	p, salt, want, ok := parsePHC(hash)
	if !ok {
		return false, ErrBadHash
	}

	got := argon2.IDKey([]byte(normalPassword(password)), salt, p.passes, p.memory, p.lanes, uint32(len(want)))

	return equalBytes(got, want), nil
}

// hashParams are the Argon2id parameters a hash was made with.
type hashParams struct {
	memory, passes uint32
	lanes          uint8
}

// defaultParams are the parameters new hashes are made with.
var defaultParams = hashParams{memory: hashMemory, passes: hashPasses, lanes: hashLanes}

// String is the parameters as a PHC string has them, "m=65536,t=3,p=4".
func (p hashParams) String() string {
	return fmt.Sprintf("m=%d,t=%d,p=%d", p.memory, p.passes, p.lanes)
}

// hashWith is password's hash, made with salt and p, as a PHC string.
func hashWith(password string, salt []byte, p hashParams) string {
	key := argon2.IDKey([]byte(normalPassword(password)), salt, p.passes, p.memory, p.lanes, hashLength)

	return fmt.Sprintf("$%s$v=%d$%s$%s$%s", hashVariant, argon2.Version, p,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key))
}

// parsePHC reads a PHC string govax made: its parameters, salt, and
// hash. ok is false for anything else.
func parsePHC(hash string) (p hashParams, salt, key []byte, ok bool) {
	fields := strings.Split(hash, "$")
	if len(fields) != 6 || fields[0] != "" || fields[1] != hashVariant {
		return p, nil, nil, false
	}

	var version int
	if _, err := fmt.Sscanf(fields[2], "v=%d", &version); err != nil || version != argon2.Version {
		return p, nil, nil, false
	}

	if _, err := fmt.Sscanf(fields[3], "m=%d,t=%d,p=%d", &p.memory, &p.passes, &p.lanes); err != nil || p.passes == 0 || p.lanes == 0 {
		return p, nil, nil, false
	}

	salt, err1 := base64.RawStdEncoding.DecodeString(fields[4])
	key, err2 := base64.RawStdEncoding.DecodeString(fields[5])

	if err1 != nil || err2 != nil || len(key) == 0 {
		return p, nil, nil, false
	}

	return p, salt, key, true
}

// equalBytes compares two hashes in a time that doesn't depend on where
// they differ, so that the time a check takes tells nothing.
func equalBytes(a, b []byte) bool { return subtle.ConstantTimeCompare(a, b) == 1 }

// normalPassword is the password as it's hashed: uppercased, with every
// blank taken out. The DCL Dictionary's SET PASSWORD says that VMS ignores
// blanks typed in a password ("MY PASSWORD" is MYPASSWORD).
func normalPassword(password string) string {
	return strings.ToUpper(strings.Join(strings.Fields(password), ""))
}
