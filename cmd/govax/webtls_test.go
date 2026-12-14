package main

import (
	"bytes"
	"net/netip"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/tucats/gopackages/app-cli/settings"
)

// withWebSettings sets the web keys in values ("" to leave a key unset)
// for the test, and puts each back as it was when the test ends. The
// configuration is the process's: a test that uses this isn't parallel.
func withWebSettings(t *testing.T, values map[string]string) {
	t.Helper()

	keys := []string{webCertificateKey, webKeyKey, webInsecureKey, webHostsKey, webOriginsKey, webProxyKey}

	type saved struct {
		value string
		had   bool
	}

	old := map[string]saved{}

	for _, key := range keys {
		old[key] = saved{settings.Get(key), settings.Exists(key)}
	}

	set := func(key, value string) {
		// settings.Delete only removes a key the configuration holds, so
		// the key is set first.
		settings.Set(key, "x")

		if err := settings.Delete(key); err != nil {
			t.Fatal(err)
		}

		if value != "" {
			settings.Set(key, value)
		}
	}

	for _, key := range keys {
		set(key, values[key])
	}

	t.Cleanup(func() {
		for _, key := range keys {
			value := ""
			if old[key].had {
				value = old[key].value
			}

			set(key, value)
		}
	})
}

func TestParseWebLists(t *testing.T) {
	t.Parallel()

	if hosts, err := parseWebHosts(" vax.example.com, vax ,other.example.com"); err != nil || len(hosts) != 3 || hosts[1] != "vax" {
		t.Errorf("hosts %q, %v", hosts, err)
	}

	for _, bad := range []string{"https://vax.example.com", "vax.example.com:8443", "vax/x"} {
		if _, err := parseWebHosts(bad); err == nil {
			t.Errorf("the host %q was accepted", bad)
		}
	}

	if origins, err := parseWebOrigins("https://vax.example.com, http://localhost:8080/"); err != nil || len(origins) != 2 {
		t.Errorf("origins %q, %v", origins, err)
	}

	for _, bad := range []string{"vax.example.com", "ftp://vax.example.com", "https://vax.example.com/terminal", "https://", "https://a@vax.example.com"} {
		if _, err := parseWebOrigins(bad); err == nil {
			t.Errorf("the origin %q was accepted", bad)
		}
	}

	proxies, err := parseWebProxies("127.0.0.1, 10.1.2.3/8 ::1")
	if err != nil {
		t.Fatal(err)
	}

	want := []netip.Prefix{
		netip.MustParsePrefix("127.0.0.1/32"), netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("::1/128"),
	}
	if !slices.Equal(proxies, want) {
		t.Errorf("proxies %v, want %v", proxies, want)
	}

	for _, bad := range []string{"proxy.example.com", "10.0.0.0/40"} {
		if _, err := parseWebProxies(bad); err == nil {
			t.Errorf("the proxy %q was accepted", bad)
		}
	}
}

// TestWebUsesTLS: plain HTTP at the loopback, HTTPS elsewhere, unless the
// operator says: vax.web.insecure, or a certificate of their own.
func TestWebUsesTLS(t *testing.T) {
	for _, tc := range []struct {
		host     string
		settings map[string]string
		want     bool
	}{
		{"127.0.0.1", nil, false},
		{"localhost", nil, false},
		{"::1", nil, false},
		{"0.0.0.0", nil, true},
		{"192.168.1.5", nil, true},
		{"0.0.0.0", map[string]string{webInsecureKey: "true"}, false},
		{"127.0.0.1", map[string]string{webCertificateKey: "c.pem", webKeyKey: "k.pem"}, true},
	} {
		withWebSettings(t, tc.settings)

		if got := webUsesTLS(tc.host); got != tc.want {
			t.Errorf("at %s with %v: %v, want %v", tc.host, tc.settings, got, tc.want)
		}
	}
}

// TestWebCertificatePair: a certificate needs its key, and a key its
// certificate.
func TestWebCertificatePair(t *testing.T) {
	withWebSettings(t, map[string]string{webCertificateKey: "c.pem"})

	if err := webCertificatePairError(); err == nil || !strings.Contains(err.Error(), "give both") {
		t.Errorf("a certificate with no key: %v", err)
	}

	if err := checkWebAddress(multiuserOptions{webSet: true, webPort: 8443}); err == nil {
		t.Error("checkWebAddress didn't check the pair")
	}

	withWebSettings(t, nil)

	if err := webCertificatePairError(); err != nil {
		t.Errorf("neither: %v", err)
	}
}

// TestWebSecurity: off the loopback, govax makes its certificate in the
// root, names this computer in it, and loads the same one next time; the
// keys' lists reach the server's Config.
func TestWebSecurity(t *testing.T) {
	withWebSettings(t, map[string]string{
		webHostsKey: "vax.example.com", webOriginsKey: "https://vax.example.com", webProxyKey: "10.0.0.1",
	})

	t.Cleanup(func() {
		_ = os.Remove(inRoot(webCertificateName))
		_ = os.Remove(inRoot(webKeyName))
	})

	cfg, err := webSecurity("0.0.0.0")
	if err != nil {
		t.Fatal(err)
	}

	if cfg.Certificate == nil || !cfg.Certificate.Made {
		t.Fatal("no certificate made")
	}

	if !slices.Contains(cfg.Hosts, "vax.example.com") || len(cfg.Origins) != 1 || len(cfg.Proxies) != 1 {
		t.Errorf("hosts %q, origins %q, proxies %v", cfg.Hosts, cfg.Origins, cfg.Proxies)
	}

	if h, err := os.Hostname(); err == nil && !slices.Contains(cfg.Hosts, h) {
		t.Errorf("the hosts %q lack this computer's name %s", cfg.Hosts, h)
	}

	again, err := webSecurity("0.0.0.0")
	if err != nil {
		t.Fatal(err)
	}

	if again.Certificate.Made || again.Certificate.Fingerprint != cfg.Certificate.Fingerprint {
		t.Error("the certificate wasn't the same the second time")
	}

	var out bytes.Buffer

	writeWebListening(&out, "0.0.0.0:8443", "0.0.0.0", cfg.Certificate)

	text := out.String()
	for _, want := range []string{
		"%GOVAX-I-CERTMADE, a new self-signed certificate for the web server was made in ",
		"%GOVAX-I-LISTENING, listening for web logins at https://0.0.0.0:8443/\n",
		"-GOVAX-I-CERTIFICATE, certificate SHA-256 fingerprint " + cfg.Certificate.Fingerprint + "\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the start's lines:\n%s\nlack %q", text, want)
		}
	}

	// At the loopback, plain HTTP and no certificate.
	plain, err := webSecurity("127.0.0.1")
	if err != nil || plain.Certificate != nil {
		t.Errorf("at the loopback: %v, %v", plain.Certificate, err)
	}
}

// TestWebListeningInsecure: plain HTTP off the loopback is warned about.
func TestWebListeningInsecure(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	writeWebListening(&out, "192.168.1.5:8080", "192.168.1.5", nil)

	if text := out.String(); !strings.Contains(text, "http://192.168.1.5:8080/") || !strings.Contains(text, "%GOVAX-W-INSECURE") {
		t.Errorf("the start's lines:\n%s", text)
	}

	out.Reset()
	writeWebListening(&out, "127.0.0.1:8080", "127.0.0.1", nil)

	if strings.Contains(out.String(), "INSECURE") {
		t.Errorf("a warning at the loopback:\n%s", out.String())
	}
}
