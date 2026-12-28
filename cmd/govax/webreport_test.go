package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/webline"
)

// TestWebProblemLines: each of the web listener's refusals as govax's
// messages, within 80 columns with typical arguments.
func TestWebProblemLines(t *testing.T) {
	t.Parallel()

	cases := []struct {
		p    webline.Problem
		want []string
	}{
		{webline.Problem{Kind: webline.ProblemHost, Address: "192.0.2.7", Detail: "vax.example.com"}, []string{
			`%GOVAX-W-WEBHOST, web request for unknown host "vax.example.com" from 192.0.2.7`,
			"-GOVAX-I-REASON, the host is not in vax.web.hosts",
		}},
		{webline.Problem{Kind: webline.ProblemHost, Address: "192.0.2.7"}, []string{
			"%GOVAX-W-WEBHOST, web request for no host from 192.0.2.7",
			"-GOVAX-I-REASON, the host is not in vax.web.hosts",
		}},
		{webline.Problem{Kind: webline.ProblemOrigin, Address: "192.0.2.7", Detail: "https://evil.example"}, []string{
			"%GOVAX-W-WEBORIGIN, terminal for a page with origin https://evil.example refused to 192.0.2.7",
			"-GOVAX-I-REASON, the origin is not the server's own or in vax.web.origins",
		}},
		{webline.Problem{Kind: webline.ProblemTLS, Address: "192.0.2.7", Detail: "remote error: tls: unknown certificate"}, []string{
			"%GOVAX-W-WEBTLS, TLS handshake from 192.0.2.7 failed",
			"-GOVAX-I-REASON, the client does not trust the server's certificate",
		}},
		{webline.Problem{Kind: webline.ProblemTLS, Address: "192.0.2.7", Detail: "tls: something new"}, []string{
			"%GOVAX-W-WEBTLS, TLS handshake from 192.0.2.7 failed",
		}},
		{webline.Problem{Kind: webline.ProblemPending, Address: "192.0.2.7"}, []string{
			"%GOVAX-W-WEBBUSY, terminal refused to 192.0.2.7, too many connections waiting to log in",
		}},
		{webline.Problem{Kind: webline.ProblemConnections, Address: "192.0.2.7"}, []string{
			"%GOVAX-W-WEBFULL, web connection from 192.0.2.7 closed, too many connections",
			"-GOVAX-I-REASON, the limits are vax.web.connections and vax.web.connections.address",
		}},
	}

	for _, c := range cases {
		got := webProblemLines(c.p)
		if strings.Join(got, "\n") != strings.Join(c.want, "\n") {
			t.Errorf("%+v:\n got  %q\n want %q", c.p, got, c.want)
		}
	}
}

// TestWebReportsQuiet: with no --verbose, the listener tells the
// operator nothing (no Event, no Problem), and a headless system logs
// its events and refusals as they are.
func TestWebReportsQuiet(t *testing.T) {
	t.Parallel()

	if event, problem := webReports(nil, false, nil); event != nil || problem != nil {
		t.Error("webReports without --verbose gave the listener hooks")
	}

	var logged []string

	log := func(text string) { logged = append(logged, text) }

	if event, problem := headlessWebReports(log, false); event == nil || problem != nil {
		t.Error("a headless system's quiet hooks: want the log for events, no Problem")
	}

	_, problem := headlessWebReports(log, true)
	problem(webline.Problem{Kind: webline.ProblemPending, Address: "192.0.2.7"})

	if len(logged) != 1 || !strings.HasPrefix(logged[0], "%GOVAX-W-WEBBUSY, ") {
		t.Errorf("logged %q", logged)
	}
}

// TestWebCertificateLines: a certificate taken up again, govax's own
// made again, and each reason one couldn't be, as govax's messages.
func TestWebCertificateLines(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	certPath, keyPath := filepath.Join(dir, "web.pem"), filepath.Join(dir, "web.key")

	c, err := webline.LoadCertificate(certPath, keyPath, []string{"localhost"}, true)
	if err != nil {
		t.Fatal(err)
	}

	made := webCertificateLines(c, certPath, nil)
	if len(made) != 2 || made[0] != "%GOVAX-I-CERTMADE, a new self-signed certificate for the web server was made in "+certPath ||
		made[1] != "-GOVAX-I-CERTIFICATE, certificate SHA-256 fingerprint "+c.Fingerprint {
		t.Errorf("made: %q", made)
	}

	again, err := webline.LoadCertificate(certPath, keyPath, []string{"localhost"}, false)
	if err != nil {
		t.Fatal(err)
	}

	if got := webCertificateLines(again, "/srv/tailnet.pem", nil); len(got) != 2 ||
		got[0] != `%GOVAX-I-CERTRELOADED, web certificate reloaded from "/srv/tailnet.pem"` {
		t.Errorf("reloaded: %q", got)
	}

	// The reasons, each from the error a load gives.
	_ = os.Chmod(keyPath, 0o644)
	_, exposed := webline.LoadCertificate(certPath, keyPath, nil, false)
	_ = os.Chmod(keyPath, 0o600)

	_, missing := webline.LoadCertificate(filepath.Join(dir, "none.pem"), keyPath, nil, false)

	_ = os.WriteFile(filepath.Join(dir, "junk.pem"), []byte("not a certificate\n"), 0o600)
	_, junk := webline.LoadCertificate(filepath.Join(dir, "junk.pem"), keyPath, nil, false)

	for _, c := range []struct {
		err    error
		reason string
	}{
		{exposed, "the key file is open to others - chmod 600 it"},
		{missing, "the certificate or its key is missing"},
		{junk, "the files are not a certificate and its key in PEM"},
	} {
		got := webCertificateLines(nil, "/srv/tailnet.pem", c.err)
		want := []string{
			`%GOVAX-W-CERTKEPT, web certificate "/srv/tailnet.pem" not reloaded, old one kept`,
			"-GOVAX-I-REASON, " + c.reason,
		}

		if c.err == nil || strings.Join(got[:min(2, len(got))], "\n") != strings.Join(want, "\n") {
			t.Errorf("%v: %q, want %q", c.err, got, want)
		}

		for _, line := range got[:2] {
			if len(line) > 80 {
				t.Errorf("over 80 columns: %q", line)
			}
		}
	}
}
