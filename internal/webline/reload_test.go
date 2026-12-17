package webline

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// reloads collects what a Server tells Config.CertificateReloaded.
type reloads struct {
	mu     sync.Mutex
	certs  []*Certificate
	errors []error
}

func (r *reloads) reloaded(c *Certificate, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if err != nil {
		r.errors = append(r.errors, err)
	} else {
		r.certs = append(r.certs, c)
	}
}

func (r *reloads) counts() (certs, errs int) {
	r.mu.Lock()
	defer r.mu.Unlock()

	return len(r.certs), len(r.errors)
}

// madePair makes a self-signed certificate for localhost in a directory
// of its own, and returns its files' contents and its leaf.
func madePair(t *testing.T) (certPEM, keyPEM []byte, leaf *x509.Certificate) {
	t.Helper()

	certPath, keyPath := certFiles(t)

	c, err := LoadCertificate(certPath, keyPath, []string{"localhost"}, true)
	if err != nil {
		t.Fatal(err)
	}

	certPEM, _ = os.ReadFile(certPath)
	keyPEM, _ = os.ReadFile(keyPath)

	return certPEM, keyPEM, c.leaf()
}

// writePair writes a certificate's and key's files, their modification
// time set to when, so that the change is seen whatever the file
// system's clock resolution.
func writePair(t *testing.T, certPath, keyPath string, certPEM, keyPEM []byte, when time.Time) {
	t.Helper()

	for _, f := range []struct {
		path string
		data []byte
	}{{certPath, certPEM}, {keyPath, keyPEM}} {
		if err := os.WriteFile(f.path, f.data, 0o600); err != nil {
			t.Fatal(err)
		}

		if err := os.Chmod(f.path, 0o600); err != nil {
			t.Fatal(err)
		}

		if err := os.Chtimes(f.path, when, when); err != nil {
			t.Fatal(err)
		}
	}
}

// presented is the certificate the server at addr presents in a
// handshake, checked against roots.
func presented(t *testing.T, addr string, roots *x509.CertPool) *x509.Certificate {
	t.Helper()

	conn, err := tls.Dial("tcp", addr, &tls.Config{RootCAs: roots, ServerName: "localhost", MinVersion: tls.VersionTLS12})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	return conn.ConnectionState().PeerCertificates[0]
}

// TestCertificateReload: a certificate renewed in its files is taken up
// once the files have settled, and told of; files that can't be loaded
// are told of once and leave the server with the certificate it has;
// files put right are taken up again.
func TestCertificateReload(t *testing.T) {
	t.Parallel()

	aCert, aKey, aLeaf := madePair(t)
	bCert, bKey, bLeaf := madePair(t)

	roots := x509.NewCertPool()
	roots.AddCert(aLeaf)
	roots.AddCert(bLeaf)

	dir := t.TempDir()
	certPath, keyPath := filepath.Join(dir, "server.pem"), filepath.Join(dir, "server.key")
	base := time.Now().Add(-time.Hour)

	writePair(t, certPath, keyPath, aCert, aKey, base)

	c, err := LoadCertificate(certPath, keyPath, []string{"localhost"}, false)
	if err != nil {
		t.Fatal(err)
	}

	var r reloads

	// An interval this short makes every handshake look.
	_, addr := start(t, Config{Certificate: c, CertificateInterval: time.Nanosecond, CertificateReloaded: r.reloaded})

	is := func(step string, want *x509.Certificate) {
		t.Helper()

		if got := presented(t, addr, roots); !bytes.Equal(got.Raw, want.Raw) {
			t.Errorf("%s: the server presented another certificate", step)
		}
	}

	is("at the start", aLeaf)
	is("unchanged", aLeaf)

	if n, e := r.counts(); n != 0 || e != 0 {
		t.Errorf("unchanged files: %d reloads, %d errors", n, e)
	}

	// Renewed: the first look sees the change, the second sees it
	// settled and takes it up.
	writePair(t, certPath, keyPath, bCert, bKey, base.Add(time.Minute))
	is("just changed", aLeaf)
	is("settled", bLeaf)
	is("after", bLeaf)

	if n, e := r.counts(); n != 1 || e != 0 || !bytes.Equal(r.certs[0].leaf().Raw, bLeaf.Raw) || r.certs[0].Made {
		t.Errorf("renewed: %d reloads, %d errors", n, e)
	}

	// A certificate that doesn't go with its key: kept out, told once.
	writePair(t, certPath, keyPath, aCert, bKey, base.Add(2*time.Minute))
	is("mismatched", bLeaf)
	is("mismatched, settled", bLeaf)
	is("mismatched, again", bLeaf)

	if n, e := r.counts(); n != 1 || e != 1 {
		t.Errorf("mismatched: %d reloads, %d errors", n, e)
	}

	// A key that others may read: told as ErrKeyExposed.
	writePair(t, certPath, keyPath, aCert, aKey, base.Add(3*time.Minute))

	if err := os.Chmod(keyPath, 0o644); err != nil {
		t.Fatal(err)
	}

	is("exposed", bLeaf)
	is("exposed, settled", bLeaf)

	if _, e := r.counts(); e != 2 || !errors.Is(r.errors[1], ErrKeyExposed) {
		t.Errorf("an exposed key: %d errors (%v)", e, r.errors)
	}

	// Put right: taken up.
	writePair(t, certPath, keyPath, aCert, aKey, base.Add(4*time.Minute))
	is("put right", bLeaf)
	is("put right, settled", aLeaf)

	if n, e := r.counts(); n != 2 || e != 2 {
		t.Errorf("put right: %d reloads, %d errors", n, e)
	}
}

// TestCertificateLookInterval: the files are looked at no more often
// than the interval, and a change is taken up at the second look that
// finds it.
func TestCertificateLookInterval(t *testing.T) {
	t.Parallel()

	aCert, aKey, aLeaf := madePair(t)
	bCert, bKey, bLeaf := madePair(t)

	roots := x509.NewCertPool()
	roots.AddCert(aLeaf)
	roots.AddCert(bLeaf)

	dir := t.TempDir()
	certPath, keyPath := filepath.Join(dir, "server.pem"), filepath.Join(dir, "server.key")
	writePair(t, certPath, keyPath, aCert, aKey, time.Now().Add(-time.Hour))

	c, err := LoadCertificate(certPath, keyPath, []string{"localhost"}, false)
	if err != nil {
		t.Fatal(err)
	}

	var r reloads

	s, addr := start(t, Config{Certificate: c, CertificateInterval: time.Hour, CertificateReloaded: r.reloaded})

	// The first handshake looks, and sets the next look an hour on.
	presented(t, addr, roots)
	writePair(t, certPath, keyPath, bCert, bKey, time.Now().Add(-time.Minute))

	for range 3 {
		if got := presented(t, addr, roots); !bytes.Equal(got.Raw, aLeaf.Raw) {
			t.Fatal("the files were looked at before the interval had passed")
		}
	}

	// An hour on, the change is seen; two hours on, taken up.
	now := time.Now()
	s.lookAtCertificate(now.Add(time.Hour + time.Second))

	if n, _ := r.counts(); n != 0 {
		t.Error("a change was taken up at the first look that found it")
	}

	s.lookAtCertificate(now.Add(2*time.Hour + 2*time.Second))

	if n, _ := r.counts(); n != 1 || !bytes.Equal(s.cert.Load().leaf().Raw, bLeaf.Raw) {
		t.Error("a settled change wasn't taken up")
	}
}

// TestCertificateOwnRemade: govax's own certificate, near its end, is
// made again by a running server, which presents the new one.
func TestCertificateOwnRemade(t *testing.T) {
	t.Parallel()

	certPath, keyPath := certFiles(t)

	made, err := LoadCertificate(certPath, keyPath, []string{"localhost"}, true)
	if err != nil {
		t.Fatal(err)
	}

	// Rewrite it to end tomorrow, signed by its own key, and read it as
	// the server would have at its start.
	keyPEM, _ := os.ReadFile(keyPath)
	block, _ := pem.Decode(keyPEM)

	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}

	template := *made.leaf()
	template.NotAfter = time.Now().Add(24 * time.Hour)

	der, err := x509.CreateCertificate(nil, &template, &template, made.leaf().PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}

	old, err := readCertificate(certPath, keyPath)
	if err != nil {
		t.Fatal(err)
	}

	old.loadedFrom(certPath, keyPath, []string{"localhost"}, true, stampOf(certPath, keyPath))

	var r reloads

	s, _ := start(t, Config{Certificate: old, CertificateReloaded: r.reloaded})

	s.lookAtCertificate(time.Now())

	now := s.cert.Load()
	if n, e := r.counts(); n != 1 || e != 0 || !now.Made || now.Fingerprint == old.Fingerprint ||
		time.Until(now.NotAfter) < 800*24*time.Hour {
		t.Errorf("near its end: %d reloads, %d errors, made %v", n, e, now.Made)
	}
}
