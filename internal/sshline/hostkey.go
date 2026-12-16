package sshline

import (
	"crypto"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"

	"golang.org/x/crypto/ssh"
)

// The host key (docs/planning/PHASE-147 - SSH.md, Decision 3).
//
// An SSH server proves who it is with a key pair. The client is sent the
// public key, and the server signs the handshake with the private key,
// which only it holds. A client remembers each server's public key (in
// OpenSSH, ~/.ssh/known_hosts) and warns if a server it knew offers a
// different one later: someone may be pretending to be it. So the key
// must stay the same from one run of govax to the next, and must be kept
// secret.
//
// govax keeps the private key in a host file, in OpenSSH's own format, so
// that ssh-keygen can read it. If the file doesn't exist, govax makes an
// Ed25519 key and writes it there, with mode 0600 (read and written by
// its owner only), and its public key beside it, in the ".pub" file a
// user can be given. A key file that others may read or change is
// refused, as sshd refuses one: anyone who has the key can pretend to be
// the system.

// HostKey is a loaded host key.
type HostKey struct {
	// Signer is the private key, for Config.HostKey.
	Signer crypto.Signer

	// Fingerprint is the public key's SHA-256 fingerprint as OpenSSH
	// shows it ("SHA256:..."), which a user compares with what their
	// client shows at the first connection.
	Fingerprint string

	// Made is whether LoadHostKey made the key, the file not existing.
	Made bool
}

// hostKeyComment is the comment a key govax makes carries.
const hostKeyComment = "govax host key"

// LoadHostKey reads the private key in the file at path, making a new
// Ed25519 key there (and its public key in path + ".pub") if the file
// doesn't exist. It refuses a file that its group or others may read or
// write (on Unix), and a key protected by a passphrase.
func LoadHostKey(path string) (HostKey, error) {
	data, err := os.ReadFile(path)

	made := false

	if errors.Is(err, fs.ErrNotExist) {
		if data, err = makeHostKey(path); err != nil {
			return HostKey{}, err
		}

		made = true
	}

	if err != nil {
		return HostKey{}, fmt.Errorf("the SSH host key %s: %w", path, err)
	}

	if err := checkKeyMode(path); err != nil {
		return HostKey{}, err
	}

	raw, err := ssh.ParseRawPrivateKey(data)

	var missing *ssh.PassphraseMissingError

	switch {
	case errors.As(err, &missing):
		return HostKey{}, fmt.Errorf("the SSH host key %s has a passphrase, which govax can't use", path)
	case err != nil:
		return HostKey{}, fmt.Errorf("the SSH host key %s: %w", path, err)
	}

	// An Ed25519 key comes back as a pointer to the key.
	if p, ok := raw.(*ed25519.PrivateKey); ok {
		raw = *p
	}

	signer, ok := raw.(crypto.Signer)
	if !ok {
		return HostKey{}, fmt.Errorf("the SSH host key %s is a %T, which can't sign", path, raw)
	}

	pub, err := ssh.NewSignerFromSigner(signer)
	if err != nil {
		return HostKey{}, fmt.Errorf("the SSH host key %s: %w", path, err)
	}

	return HostKey{Signer: signer, Fingerprint: ssh.FingerprintSHA256(pub.PublicKey()), Made: made}, nil
}

// checkKeyMode refuses a key file that its group or others may read or
// write. Windows' files have no such mode bits, and aren't checked.
func checkKeyMode(path string) error {
	if runtime.GOOS == "windows" {
		return nil
	}

	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("the SSH host key %s: %w", path, err)
	}

	if info.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("the SSH host key %s may be read or changed by others (mode %04o): "+
			"make it readable by its owner only, with chmod 600 %s", path, info.Mode().Perm(), path)
	}

	return nil
}

// makeHostKey makes a new Ed25519 key, writes it to path (mode 0600, its
// directory made with mode 0700 if it is missing) and its public key to
// path + ".pub" (mode 0600, as everything in govax's root is: a multiuser
// system's start makes the root's files owner-only, docs/SECURITY.md,
// finding S1-11), and returns the private key's file contents.
// A file that appears at path meanwhile is not overwritten.
func makeHostKey(path string) ([]byte, error) {
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}

	block, err := ssh.MarshalPrivateKey(key, hostKeyComment)
	if err != nil {
		return nil, err
	}

	data := pem.EncodeToMemory(block)

	signer, err := ssh.NewSignerFromSigner(key)
	if err != nil {
		return nil, err
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("the SSH host key %s: %w", path, err)
	}

	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, fmt.Errorf("the SSH host key %s: %w", path, err)
	}

	if _, err := f.Write(data); err != nil {
		_ = f.Close()

		return nil, fmt.Errorf("the SSH host key %s: %w", path, err)
	}

	if err := f.Close(); err != nil {
		return nil, fmt.Errorf("the SSH host key %s: %w", path, err)
	}

	public := ssh.MarshalAuthorizedKey(signer.PublicKey())
	public = append(public[:len(public)-1], []byte(" "+hostKeyComment+"\n")...)

	if err := os.WriteFile(path+".pub", public, 0o600); err != nil {
		return nil, fmt.Errorf("the public key file %s.pub: %w", path, err)
	}

	return data, nil
}
