package webline

import (
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tucats/govax/internal/websocket"
)

// problems collects the Problems a Server tells of, and its Event lines.
type problems struct {
	mu     sync.Mutex
	got    []Problem
	events []string
}

func (p *problems) problem(pr Problem) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.got = append(p.got, pr)
}

func (p *problems) event(text string) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.events = append(p.events, text)
}

// find waits for a Problem of kind, and returns it.
func (p *problems) find(t *testing.T, kind ProblemKind) Problem {
	t.Helper()

	var found Problem

	eventually(t, "a problem of its kind", func() bool {
		p.mu.Lock()
		defer p.mu.Unlock()

		for _, pr := range p.got {
			if pr.Kind == kind {
				found = pr

				return true
			}
		}

		return false
	})

	return found
}

// TestProblems: each refusal that usually means the configuration needs
// fixing is told to Config.Problem, with the client's address and what
// was refused, and not as an Event.
func TestProblems(t *testing.T) {
	t.Parallel()

	var p problems

	_, addr := start(t, Config{Problem: p.problem, Event: p.event, MaxPending: 1})

	if resp, _ := get(t, "GET", addr, "/", "evil.example"); resp.StatusCode != 403 {
		t.Errorf("an unknown host = %d, want 403", resp.StatusCode)
	}

	if pr := p.find(t, ProblemHost); pr.Address != "127.0.0.1" || pr.Detail != "evil.example" {
		t.Errorf("the unknown host: %+v", pr)
	}

	if _, err := dial(t, addr, "http://evil.example"); err == nil {
		t.Error("a page from another origin was let in")
	}

	if pr := p.find(t, ProblemOrigin); pr.Address != "127.0.0.1" || pr.Detail != "http://evil.example" {
		t.Errorf("the origin: %+v", pr)
	}

	// One terminal waits at its login dialog (no Checker: nothing logs
	// in); a second is over the limit of one.
	first, err := dial(t, addr, "")
	if err != nil {
		t.Fatal(err)
	}

	sendKeys(t, first, "\r")
	expectOutput(t, first, "\a\n\r\n\rUsername: ")

	_, err = dial(t, addr, "")

	var he *websocket.HandshakeError
	if !errors.As(err, &he) || !strings.Contains(he.Status, "503") {
		t.Errorf("a terminal over the limit: %v, want 503", err)
	}

	if pr := p.find(t, ProblemPending); pr.Address != "127.0.0.1" {
		t.Errorf("the limit: %+v", pr)
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	for _, e := range p.events {
		if strings.Contains(e, "refused") {
			t.Errorf("a refusal told as an Event too: %q", e)
		}
	}
}

// TestProblemsAsEvents: with no Problem hook, a refusal is an Event's
// line, as a headless system's log has it.
func TestProblemsAsEvents(t *testing.T) {
	t.Parallel()

	var p problems

	_, addr := start(t, Config{Event: p.event})
	get(t, "GET", addr, "/", "evil.example")

	p.mu.Lock()
	defer p.mu.Unlock()

	if want := `request refused to 127.0.0.1: unknown host "evil.example"`; len(p.events) != 1 || p.events[0] != want {
		t.Errorf("events %q, want %q", p.events, want)
	}
}

// TestProblemTLS: a handshake that failed, the client not trusting the
// certificate, is told as a Problem; a connection closed before it
// says anything is not, nor plain HTTP, which is answered with a
// redirect (redirect.go).
func TestProblemTLS(t *testing.T) {
	t.Parallel()

	certPath, keyPath := certFiles(t)

	cert, err := LoadCertificate(certPath, keyPath, []string{"127.0.0.1"}, true)
	if err != nil {
		t.Fatal(err)
	}

	var p problems

	_, addr := start(t, Config{Certificate: cert, Problem: p.problem})

	// Closed at once: an EOF, no Problem.
	idle, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}

	_ = idle.Close()

	if resp, _, _ := plainAt(t, addr, "GET / HTTP/1.1\r\nHost: 127.0.0.1\r\n\r\n"); resp.StatusCode != http.StatusFound {
		t.Errorf("plain HTTP at HTTPS = %d, want 302", resp.StatusCode)
	}

	// A client that doesn't trust the certificate gives up on the
	// handshake.
	if conn, err := tls.Dial("tcp", addr, &tls.Config{MinVersion: tls.VersionTLS12}); err == nil {
		conn.Close()
		t.Error("a client trusted the self-signed certificate")
	}

	pr := p.find(t, ProblemTLS)
	if pr.Address != "127.0.0.1" || !strings.Contains(pr.Detail, "bad certificate") {
		t.Errorf("the handshake: %+v", pr)
	}

	// The closed connection's EOF and the plain HTTP, had they been
	// told, came first.
	time.Sleep(50 * time.Millisecond)

	p.mu.Lock()
	defer p.mu.Unlock()

	if len(p.got) != 1 {
		t.Errorf("problems %+v, want the untrusting client's alone", p.got)
	}
}

// TestTLSProblemLines: net/http's log lines read as Problems.
func TestTLSProblemLines(t *testing.T) {
	t.Parallel()

	cases := []struct {
		line string
		ok   bool
		want Problem
	}{
		{"http: TLS handshake error from 10.0.0.7:5123: tls: first record does not look like a TLS handshake", true,
			Problem{Kind: ProblemTLS, Address: "10.0.0.7", Detail: "tls: first record does not look like a TLS handshake"}},
		{"http: TLS handshake error from [::1]:5123: remote error: tls: bad certificate", true,
			Problem{Kind: ProblemTLS, Address: "::1", Detail: "remote error: tls: bad certificate"}},
		{"http: TLS handshake error from 10.0.0.7:5123: EOF", false, Problem{}},
		{"http: TLS handshake error from 10.0.0.7:5123: " + errPlainHTTP.Error(), false, Problem{}},
		{"http: response.WriteHeader on hijacked connection", false, Problem{}},
	}

	for _, c := range cases {
		got, ok := tlsProblem(c.line)
		if ok != c.ok || got != c.want {
			t.Errorf("%q: %+v, %v; want %+v, %v", c.line, got, ok, c.want, c.ok)
		}
	}
}
