package webline

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/websocket"
)

// certFiles are a certificate's and its key's paths in a test's own
// directory.
func certFiles(t *testing.T) (string, string) {
	t.Helper()

	dir := t.TempDir()

	return filepath.Join(dir, "certs", "web_certificate.pem"), filepath.Join(dir, "certs", "web_key.pem")
}

// TestCertificateMade: govax's own certificate is made on first use, with
// the names given and a key only its owner may read, and is the same
// certificate when loaded again.
func TestCertificateMade(t *testing.T) {
	t.Parallel()

	certPath, keyPath := certFiles(t)
	names := []string{"localhost", "127.0.0.1", "::1", "vax.example.com"}

	c, err := LoadCertificate(certPath, keyPath, names, true)
	if err != nil {
		t.Fatal(err)
	}

	if !c.Made || len(c.Fingerprint) != 32*3-1 {
		t.Errorf("made %v, fingerprint %q", c.Made, c.Fingerprint)
	}

	for _, name := range names {
		if err := c.leaf().VerifyHostname(name); err != nil {
			t.Errorf("the certificate doesn't name %s: %v", name, err)
		}
	}

	if left := time.Until(c.NotAfter); left < 800*24*time.Hour || left > madeLifetime {
		t.Errorf("the certificate lasts %v", left)
	}

	// The whole span counts, not only what's left: Apple's systems refuse
	// a certificate whose span is over 825 days.
	if leaf := c.leaf(); leaf.NotAfter.Sub(leaf.NotBefore) > 825*24*time.Hour {
		t.Errorf("the certificate spans %v", leaf.NotAfter.Sub(leaf.NotBefore))
	}

	if runtime.GOOS != "windows" {
		if info, err := os.Stat(keyPath); err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("the key's mode: %v %v", info.Mode().Perm(), err)
		}
	}

	again, err := LoadCertificate(certPath, keyPath, names[:2], true)
	if err != nil {
		t.Fatal(err)
	}

	if again.Made || again.Fingerprint != c.Fingerprint {
		t.Errorf("loaded again: made %v, fingerprint changed %v", again.Made, again.Fingerprint != c.Fingerprint)
	}

	// A name it doesn't have makes it again.
	more, err := LoadCertificate(certPath, keyPath, append(names, "other.example.com"), true)
	if err != nil {
		t.Fatal(err)
	}

	if !more.Made || more.Fingerprint == c.Fingerprint || more.leaf().VerifyHostname("other.example.com") != nil {
		t.Error("a certificate lacking a name wasn't made again")
	}
}

// TestCertificateRenewed: govax's own certificate near its end is made
// again; the operator's is used as it is, or refused if missing.
func TestCertificateRenewed(t *testing.T) {
	t.Parallel()

	certPath, keyPath := certFiles(t)

	c, err := LoadCertificate(certPath, keyPath, []string{"localhost"}, true)
	if err != nil {
		t.Fatal(err)
	}

	// Rewrite it to end tomorrow, signed by its own key.
	keyPEM, _ := os.ReadFile(keyPath)
	block, _ := pem.Decode(keyPEM)

	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}

	template := *c.leaf()
	template.NotAfter = time.Now().Add(24 * time.Hour)

	der, err := x509.CreateCertificate(nil, &template, &template, c.leaf().PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644); err != nil {
		t.Fatal(err)
	}

	// As the operator's, it is used as it is.
	theirs, err := LoadCertificate(certPath, keyPath, []string{"localhost", "elsewhere.example.com"}, false)
	if err != nil || theirs.Made || time.Until(theirs.NotAfter) > 25*time.Hour {
		t.Errorf("the operator's certificate: made %v, %v", theirs != nil && theirs.Made, err)
	}

	renewed, err := LoadCertificate(certPath, keyPath, []string{"localhost"}, true)
	if err != nil {
		t.Fatal(err)
	}

	if !renewed.Made || time.Until(renewed.NotAfter) < 800*24*time.Hour {
		t.Error("a certificate near its end wasn't made again")
	}

	missing := filepath.Join(t.TempDir(), "none.pem")
	if _, err := LoadCertificate(missing, keyPath, nil, false); err == nil {
		t.Error("the operator's missing certificate was accepted")
	}
}

// TestCertificateTooLong: govax's own certificate spanning longer than
// Apple's systems accept (as govax once made them, an hour over) is made
// again; the operator's is used as it is.
func TestCertificateTooLong(t *testing.T) {
	t.Parallel()

	certPath, keyPath := certFiles(t)

	c, err := LoadCertificate(certPath, keyPath, []string{"localhost"}, true)
	if err != nil {
		t.Fatal(err)
	}

	// Rewrite it to span madeLifetime and an hour, signed by its own key.
	keyPEM, _ := os.ReadFile(keyPath)
	block, _ := pem.Decode(keyPEM)

	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}

	template := *c.leaf()
	template.NotAfter = template.NotBefore.Add(madeLifetime + time.Hour)

	der, err := x509.CreateCertificate(nil, &template, &template, c.leaf().PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644); err != nil {
		t.Fatal(err)
	}

	theirs, err := LoadCertificate(certPath, keyPath, []string{"localhost"}, false)
	if err != nil || theirs.Made {
		t.Errorf("the operator's certificate: made %v, %v", theirs != nil && theirs.Made, err)
	}

	remade, err := LoadCertificate(certPath, keyPath, []string{"localhost"}, true)
	if err != nil {
		t.Fatal(err)
	}

	if leaf := remade.leaf(); !remade.Made || leaf.NotAfter.Sub(leaf.NotBefore) > madeLifetime {
		t.Error("a certificate spanning too long wasn't made again")
	}
}

// TestCertificateKeyMode: a key others may read is refused.
func TestCertificateKeyMode(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "windows" {
		t.Skip("no mode bits")
	}

	certPath, keyPath := certFiles(t)

	if _, err := LoadCertificate(certPath, keyPath, []string{"localhost"}, true); err != nil {
		t.Fatal(err)
	}

	if err := os.Chmod(keyPath, 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := LoadCertificate(certPath, keyPath, []string{"localhost"}, true); err == nil || !strings.Contains(err.Error(), "chmod 600") {
		t.Errorf("a key others may read: %v", err)
	}
}

// startTLS runs a Server with cfg and a new certificate on the loopback,
// and returns its address and a TLS configuration that trusts the
// certificate.
func startTLS(t *testing.T, cfg Config) (string, *tls.Config) {
	t.Helper()

	certPath, keyPath := certFiles(t)

	c, err := LoadCertificate(certPath, keyPath, []string{"localhost", "127.0.0.1", "vax.example.com"}, true)
	if err != nil {
		t.Fatal(err)
	}

	cfg.Certificate = c
	_, addr := start(t, cfg)

	roots := x509.NewCertPool()
	roots.AddCert(c.leaf())

	return addr, &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
}

// TestHTTPS: the page over TLS, HTTP/1.1 only, with the policy's wss:
// and Strict-Transport-Security for a name (not an address).
func TestHTTPS(t *testing.T) {
	t.Parallel()

	addr, tc := startTLS(t, Config{Hosts: []string{"vax.example.com"}})

	client := &http.Client{Transport: &http.Transport{TLSClientConfig: tc, ForceAttemptHTTP2: true}}

	for _, host := range []string{addr, "vax.example.com"} {
		req, err := http.NewRequest("GET", "https://"+addr+"/", nil)
		if err != nil {
			t.Fatal(err)
		}

		req.Host = host

		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}

		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()

		if resp.StatusCode != 200 || resp.ProtoMajor != 1 {
			t.Errorf("GET / at %s = %d over %s", host, resp.StatusCode, resp.Proto)
		}

		if csp := resp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "wss://"+host) {
			t.Errorf("the policy at %s: %q", host, csp)
		}

		hsts := resp.Header.Get("Strict-Transport-Security")
		if (host == addr) != (hsts == "") {
			t.Errorf("Strict-Transport-Security at %s: %q", host, hsts)
		}
	}

	// Plain HTTP to the TLS port isn't served: it is sent to HTTPS
	// (TestRedirectToHTTPS).
	if resp, _, _ := plainAt(t, addr, "GET / HTTP/1.1\r\nHost: "+addr+"\r\n\r\n"); resp.StatusCode != http.StatusFound {
		t.Errorf("plain HTTP at the TLS port = %d", resp.StatusCode)
	}
}

// TestTerminalOverTLS: a WebSocket over TLS, from the page's https
// origin, reaches the dialog; an http origin is another origin.
func TestTerminalOverTLS(t *testing.T) {
	t.Parallel()

	addr, tc := startTLS(t, Config{})

	dial := func(origin string) (*websocket.Conn, error) {
		raw, err := net.Dial("tcp", addr)
		if err != nil {
			t.Fatal(err)
		}

		t.Cleanup(func() { _ = raw.Close() })

		config := tc.Clone()
		config.ServerName = "127.0.0.1"
		conn := tls.Client(raw, config)

		return websocket.Dial(conn, websocket.DialOptions{Host: addr, Path: terminalPath, Origin: origin}, websocket.Options{})
	}

	ws, err := dial("https://" + addr)
	if err != nil {
		t.Fatal(err)
	}

	sendKeys(t, ws, "\r")
	expectOutput(t, ws, "\a\n\r\n\rUsername: ")

	var he *websocket.HandshakeError
	if _, err := dial("http://" + addr); !errors.As(err, &he) || !strings.Contains(he.Status, "403") {
		t.Errorf("an http origin at the TLS server: %v", err)
	}
}

// TestProxy: behind a proxy named in Config.Proxies, the client's address
// is X-Forwarded-For's last address that isn't a proxy's, and the scheme
// X-Forwarded-Proto's; from anywhere else, both headers are ignored.
func TestProxy(t *testing.T) {
	t.Parallel()

	s, err := New(Config{Proxies: []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8"), netip.MustParsePrefix("10.9.0.0/16")}})
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		peer, forwarded, proto string
		client, scheme         string
	}{
		{"127.0.0.1:5000", "203.0.113.7", "https", "203.0.113.7", "https"},
		{"127.0.0.1:5000", "198.51.100.1, 203.0.113.7", "", "203.0.113.7", "http"},
		{"127.0.0.1:5000", "198.51.100.1, 203.0.113.7, 10.9.1.1", "http, https", "203.0.113.7", "https"},
		{"127.0.0.1:5000", "garbage, 203.0.113.7", "", "203.0.113.7", "http"},
		{"127.0.0.1:5000", "203.0.113.7, garbage", "", "127.0.0.1", "http"},
		{"127.0.0.1:5000", "", "", "127.0.0.1", "http"},
		{"[::ffff:127.0.0.1]:5000", "203.0.113.7", "", "203.0.113.7", "http"},
		{"192.0.2.5:5000", "203.0.113.7", "https", "192.0.2.5", "http"},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = tc.peer

		if tc.forwarded != "" {
			r.Header.Set("X-Forwarded-For", tc.forwarded)
		}

		if tc.proto != "" {
			r.Header.Set("X-Forwarded-Proto", tc.proto)
		}

		if got := s.clientAddress(r); got != tc.client {
			t.Errorf("from %s, forwarded %q: client %s, want %s", tc.peer, tc.forwarded, got, tc.client)
		}

		if got := s.scheme(r); got != tc.scheme {
			t.Errorf("from %s, proto %q: scheme %s, want %s", tc.peer, tc.proto, got, tc.scheme)
		}
	}
}
