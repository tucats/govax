package sshline

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/pem"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func TestHostKeyMadeThenKept(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "keys", "ssh_host_ed25519_key")

	first, err := LoadHostKey(path)
	if err != nil {
		t.Fatal(err)
	}

	if !first.Made || !strings.HasPrefix(first.Fingerprint, "SHA256:") {
		t.Errorf("first load: made %v, fingerprint %q", first.Made, first.Fingerprint)
	}

	if runtime.GOOS != "windows" {
		for file, want := range map[string]os.FileMode{
			path: 0o600, path + ".pub": 0o644, filepath.Dir(path): 0o700,
		} {
			info, err := os.Stat(file)
			if err != nil {
				t.Fatal(err)
			}

			if got := info.Mode().Perm(); got != want {
				t.Errorf("%s: mode %04o, want %04o", file, got, want)
			}
		}
	}

	// The .pub file is the same key, in authorized_keys form.
	pubText, err := os.ReadFile(path + ".pub")
	if err != nil {
		t.Fatal(err)
	}

	pub, comment, _, _, err := ssh.ParseAuthorizedKey(pubText)
	if err != nil {
		t.Fatal(err)
	}

	if ssh.FingerprintSHA256(pub) != first.Fingerprint || comment != hostKeyComment || pub.Type() != ssh.KeyAlgoED25519 {
		t.Errorf("the .pub file: %s %q %s", ssh.FingerprintSHA256(pub), comment, pub.Type())
	}

	// The second load keeps it.
	second, err := LoadHostKey(path)
	if err != nil {
		t.Fatal(err)
	}

	if second.Made || second.Fingerprint != first.Fingerprint {
		t.Errorf("second load: made %v, fingerprint %q, want %q", second.Made, second.Fingerprint, first.Fingerprint)
	}

	// And a server takes it.
	if _, err := New(Config{HostKey: second.Signer, Authenticate: func(string, string, string) error { return nil },
		Login: func(*Line) error { return nil }}); err != nil {
		t.Error(err)
	}
}

func TestHostKeyModeRefused(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "windows" {
		t.Skip("Windows files have no mode bits")
	}

	path := filepath.Join(t.TempDir(), "key")

	if _, err := LoadHostKey(path); err != nil {
		t.Fatal(err)
	}

	if err := os.Chmod(path, 0o640); err != nil {
		t.Fatal(err)
	}

	_, err := LoadHostKey(path)
	if err == nil || !strings.Contains(err.Error(), "chmod 600") {
		t.Errorf("a key the group may read: %v", err)
	}
}

func TestHostKeyOtherTypesAndPassphrase(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	write := func(name string, block *pem.Block) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, pem.EncodeToMemory(block), 0o600); err != nil {
			t.Fatal(err)
		}

		return path
	}

	plain, err := ssh.MarshalPrivateKey(key, "ecdsa")
	if err != nil {
		t.Fatal(err)
	}

	if hk, err := LoadHostKey(write("ecdsa", plain)); err != nil || hk.Made {
		t.Errorf("an ECDSA key: %v, made %v", err, hk.Made)
	}

	locked, err := ssh.MarshalPrivateKeyWithPassphrase(key, "locked", []byte("pass"))
	if err != nil {
		t.Fatal(err)
	}

	if _, err := LoadHostKey(write("locked", locked)); err == nil || !strings.Contains(err.Error(), "passphrase") {
		t.Errorf("a key with a passphrase: %v", err)
	}

	if _, err := LoadHostKey(write("junk", &pem.Block{Type: "NOT A KEY", Bytes: []byte("x")})); err == nil {
		t.Error("a file that isn't a key was accepted")
	}
}
