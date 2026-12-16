package webline

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

// plainAt sends raw, a plain HTTP request or anything else, to addr,
// and returns the response the server writes and whether it closed the
// connection after it.
func plainAt(t *testing.T, addr, raw string) (*http.Response, string, bool) {
	t.Helper()

	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))

	if _, err := io.WriteString(conn, raw); err != nil {
		t.Fatal(err)
	}

	r := bufio.NewReader(conn)

	resp, err := http.ReadResponse(r, nil)
	if err != nil {
		t.Fatalf("no response to %q: %v", raw, err)
	}

	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()

	_, err = r.ReadByte()

	return resp, string(body), err == io.EOF
}

// TestRedirectToHTTPS: plain HTTP at the HTTPS port is sent to https://
// at the same host, port, and path, and the connection closed; the
// redirect's target is served.
func TestRedirectToHTTPS(t *testing.T) {
	t.Parallel()

	var p problems

	addr, tc := startTLS(t, Config{Hosts: []string{"vax.example.com"}, Problem: p.problem})

	_, port, _ := net.SplitHostPort(addr)

	cases := []struct{ request, location string }{
		{"GET / HTTP/1.1\r\nHost: " + addr + "\r\n\r\n", "https://" + addr + "/"},
		{"GET /main.js?x=1 HTTP/1.1\r\nHost: " + addr + "\r\n\r\n", "https://" + addr + "/main.js?x=1"},
		{"HEAD / HTTP/1.1\r\nHost: vax.example.com:" + port + "\r\n\r\n", "https://vax.example.com:" + port + "/"},
		{"POST /x HTTP/1.1\r\nHost: VAX.example.com:" + port + "\r\nContent-Length: 0\r\n\r\n", "https://VAX.example.com:" + port + "/x"},

		// A Host with no port: the port the client reached.
		{"GET / HTTP/1.1\r\nHost: vax.example.com\r\n\r\n", "https://vax.example.com:" + port + "/"},
		{"GET / HTTP/1.1\r\nHost: [::1]\r\n\r\n", "https://[::1]:" + port + "/"},
	}

	for _, c := range cases {
		resp, body, closed := plainAt(t, addr, c.request)

		if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != c.location {
			t.Errorf("%q: %d to %q, want 302 to %q", c.request, resp.StatusCode, resp.Header.Get("Location"), c.location)
		}

		if !strings.HasPrefix(c.request, "HEAD") && !strings.Contains(body, c.location) {
			t.Errorf("%q: the body %q", c.request, body)
		}

		if resp.Header.Get("X-Content-Type-Options") != "nosniff" || !closed {
			t.Errorf("%q: nosniff %q, closed %v", c.request, resp.Header.Get("X-Content-Type-Options"), closed)
		}
	}

	// A browser follows it to the page.
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: tc}}

	resp, err := client.Get("http://" + addr + "/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	if resp.StatusCode != 200 || resp.TLS == nil || resp.Request.URL.Scheme != "https" {
		t.Errorf("following the redirect: %d at %s", resp.StatusCode, resp.Request.URL)
	}

	// None of it is a problem for the operator.
	time.Sleep(50 * time.Millisecond)

	p.mu.Lock()
	defer p.mu.Unlock()

	if len(p.got) != 0 {
		t.Errorf("problems %+v", p.got)
	}
}

// TestRedirectRefused: plain HTTP for a host the server doesn't know is
// refused as at HTTPS, and told as a Problem; a request that can't be
// read is a 400.
func TestRedirectRefused(t *testing.T) {
	t.Parallel()

	var p problems

	addr, _ := startTLS(t, Config{Problem: p.problem})

	resp, _, closed := plainAt(t, addr, "GET / HTTP/1.1\r\nHost: evil.example\r\n\r\n")
	if resp.StatusCode != http.StatusForbidden || resp.Header.Get("Location") != "" || !closed {
		t.Errorf("unknown host: %d, Location %q, closed %v", resp.StatusCode, resp.Header.Get("Location"), closed)
	}

	if pr := p.find(t, ProblemHost); pr.Address != "127.0.0.1" || pr.Detail != "evil.example" {
		t.Errorf("the problem: %+v", pr)
	}

	resp, _, closed = plainAt(t, addr, "GET / HTTP/1.1\r\n\r\n")
	if resp.StatusCode != http.StatusForbidden || !closed {
		t.Errorf("no host: %d, closed %v", resp.StatusCode, closed)
	}

	resp, _, closed = plainAt(t, addr, "GET /\r\n\r\n")
	if resp.StatusCode != http.StatusBadRequest || !closed {
		t.Errorf("a broken request: %d, closed %v", resp.StatusCode, closed)
	}
}

// TestNeitherHTTPNorTLS: what is neither goes on to TLS, whose handshake
// fails as before, told as a Problem.
func TestNeitherHTTPNorTLS(t *testing.T) {
	t.Parallel()

	var p problems

	addr, _ := startTLS(t, Config{Problem: p.problem})

	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	_, _ = io.WriteString(conn, "hello there\r\n")

	if pr := p.find(t, ProblemTLS); !strings.Contains(pr.Detail, "does not look like a TLS handshake") {
		t.Errorf("the problem: %+v", pr)
	}
}
