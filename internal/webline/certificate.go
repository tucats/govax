package webline

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

// The server's certificate (docs/planning/PHASE-180 - web login
// dialog.md, subtask 3; Phase 179's Decision 9).
//
// Over HTTPS, the server proves who it is with a certificate: a public
// key, the names the server answers to, and a signature. A browser
// trusts a certificate signed by an authority it knows (one a site buys,
// or gets from Let's Encrypt); the operator can give govax such a
// certificate and its private key (vax.web.certificate, vax.web.key).
// Otherwise govax makes its own, signed by itself ("self-signed"), the
// first time it needs one, and keeps it in the profile's root, as it
// keeps the SSH host key. A browser warns about a self-signed
// certificate once; the user compares its fingerprint, which govax shows
// when the server starts, with the one the browser shows, and accepts
// it. The private key is kept with mode 0600, and a key file others may
// read is refused: anyone who has it can pretend to be the server.
//
// A certificate govax made is made again when it is near its end, or
// when it doesn't name a host the server now answers to; one the
// operator gave is used as it is. A running server takes up a
// certificate renewed in its files, and makes its own again as it nears
// its end (reload.go).

// Certificate is a loaded certificate and its key.
type Certificate struct {
	cert tls.Certificate

	// Fingerprint is the certificate's SHA-256 fingerprint, in
	// hexadecimal pairs separated by colons, as browsers show it.
	Fingerprint string

	// Made is whether LoadCertificate made the certificate.
	Made bool

	// What the certificate was loaded from, for a reload (reload.go):
	// its files, the names it must cover, whether it is govax's own, and
	// the files' stamp as they were read. certPath is "" for one not
	// loaded from files.
	certPath, keyPath string
	names             []string
	ours              bool
	stamp             fileStamp

	// NotAfter is when the certificate ends.
	NotAfter time.Time
}

// The certificate govax makes: its organization, which marks it as
// govax's own (so that govax may make it again), how long it lasts, and
// how long before its end govax makes a new one. 825 days is the longest
// that Apple's systems accept for a certificate a user trusts.
const (
	madeOrganization = "govax"
	madeLifetime     = 825 * 24 * time.Hour
	madeRenewal      = 30 * 24 * time.Hour
)

// LoadCertificate reads a certificate and its private key, each in PEM,
// from certPath and keyPath. With ours, the files are govax's own: if
// they don't exist, or the certificate govax made there is near its end
// or doesn't name each of names (host names and IP addresses), a new
// self-signed certificate for names is made and written there. Without
// ours, the files are the operator's and must exist. A key file that its
// group or others may read or write is refused (on Unix).
func LoadCertificate(certPath, keyPath string, names []string, ours bool) (*Certificate, error) {
	// The stamp is taken before the files are read, so that a change
	// while they are read is seen at the next look (reload.go).
	stamp := stampOf(certPath, keyPath)

	c, err := readCertificate(certPath, keyPath)

	switch {
	case ours && errors.Is(err, fs.ErrNotExist):
		// None yet: make one.
	case err != nil:
		return nil, err
	case ours && slices.Contains(c.leaf().Subject.Organization, madeOrganization) &&
		(time.Until(c.NotAfter) < madeRenewal || !covers(c.leaf(), names) ||
			c.leaf().NotAfter.Sub(c.leaf().NotBefore) > madeLifetime):
		// govax's own, and near its end, naming too little, or spanning
		// longer than Apple's systems accept: make it again.
	default:
		c.loadedFrom(certPath, keyPath, names, ours, stamp)

		return c, nil
	}

	if err := makeCertificate(certPath, keyPath, names); err != nil {
		return nil, err
	}

	stamp = stampOf(certPath, keyPath)

	c, err = readCertificate(certPath, keyPath)
	if err != nil {
		return nil, err
	}

	c.Made = true
	c.loadedFrom(certPath, keyPath, names, ours, stamp)

	return c, nil
}

// loadedFrom records what c was loaded from, for a reload.
func (c *Certificate) loadedFrom(certPath, keyPath string, names []string, ours bool, stamp fileStamp) {
	c.certPath, c.keyPath, c.names, c.ours, c.stamp = certPath, keyPath, slices.Clone(names), ours, stamp
}

// leaf is the certificate itself, parsed.
func (c *Certificate) leaf() *x509.Certificate { return c.cert.Leaf }

// readCertificate reads and checks the two files.
func readCertificate(certPath, keyPath string) (*Certificate, error) {
	certPEM, err := os.ReadFile(certPath)
	if err != nil {
		return nil, fmt.Errorf("the web server's certificate %s: %w", certPath, err)
	}

	keyPEM, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, fmt.Errorf("the web server's key %s: %w", keyPath, err)
	}

	if err := checkKeyMode(keyPath); err != nil {
		return nil, err
	}

	cert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, fmt.Errorf("the web server's certificate %s and key %s: %w", certPath, keyPath, err)
	}

	if cert.Leaf == nil {
		if cert.Leaf, err = x509.ParseCertificate(cert.Certificate[0]); err != nil {
			return nil, fmt.Errorf("the web server's certificate %s: %w", certPath, err)
		}
	}

	sum := sha256.Sum256(cert.Certificate[0])

	pairs := make([]string, len(sum))
	for i, b := range sum {
		pairs[i] = fmt.Sprintf("%02X", b)
	}

	return &Certificate{cert: cert, Fingerprint: strings.Join(pairs, ":"), NotAfter: cert.Leaf.NotAfter}, nil
}

// covers reports whether cert names each of names.
func covers(cert *x509.Certificate, names []string) bool {
	for _, name := range names {
		if cert.VerifyHostname(name) != nil {
			return false
		}
	}

	return true
}

// ErrKeyExposed is the error, as errors.Is sees it, of a key file that
// its group or others may read or write (checkKeyMode).
var ErrKeyExposed = errors.New("the web server's key may be read or changed by others")

// keyExposedError is checkKeyMode's error: its text names the file and
// its mode, and errors.Is takes it for ErrKeyExposed.
type keyExposedError string

func (e keyExposedError) Error() string { return string(e) }

func (e keyExposedError) Is(target error) bool { return target == ErrKeyExposed }

// checkKeyMode refuses a key file that its group or others may read or
// write. Windows' files have no such mode bits, and aren't checked.
func checkKeyMode(path string) error {
	if runtime.GOOS == "windows" {
		return nil
	}

	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("the web server's key %s: %w", path, err)
	}

	if info.Mode().Perm()&0o077 != 0 {
		return keyExposedError(fmt.Sprintf("the web server's key %s may be read or changed by others (mode %04o): "+
			"make it readable by its owner only, with chmod 600 %s", path, info.Mode().Perm(), path))
	}

	return nil
}

// makeCertificate makes a self-signed certificate for names, with a new
// ECDSA P-256 key, and writes the key to keyPath (mode 0600) and the
// certificate to certPath (mode 0644), each through a new file renamed
// into place, their directories made with mode 0700 if missing.
func makeCertificate(certPath, keyPath string, names []string) error {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}

	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return err
	}

	// The certificate starts an hour ago, for a client whose clock is a
	// little behind, and its whole span, from NotBefore to NotAfter, is
	// madeLifetime: Apple's systems refuse a certificate whose span is
	// longer, even by that hour.
	notBefore := time.Now().Add(-time.Hour)
	template := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "govax web terminal", Organization: []string{madeOrganization}},
		NotBefore:             notBefore,
		NotAfter:              notBefore.Add(madeLifetime),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}

	for _, name := range names {
		if ip := net.ParseIP(name); ip != nil {
			template.IPAddresses = append(template.IPAddresses, ip)
		} else if name != "" {
			template.DNSNames = append(template.DNSNames, name)
		}
	}

	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return err
	}

	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return err
	}

	if err := writeFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}), 0o600); err != nil {
		return fmt.Errorf("the web server's key %s: %w", keyPath, err)
	}

	if err := writeFile(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644); err != nil {
		return fmt.Errorf("the web server's certificate %s: %w", certPath, err)
	}

	return nil
}

// writeFile writes data to path with mode, through a new file in the same
// directory renamed over it, so that a reader never sees half a file and
// the mode is the new file's from the start.
func writeFile(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}

	f, err := os.CreateTemp(dir, ".govax-cert-*")
	if err != nil {
		return err
	}

	name := f.Name()

	err = f.Chmod(mode)
	if err == nil {
		_, err = f.Write(data)
	}

	if cerr := f.Close(); err == nil {
		err = cerr
	}

	if err == nil {
		err = os.Rename(name, path)
	}

	if err != nil {
		_ = os.Remove(name)
	}

	return err
}
