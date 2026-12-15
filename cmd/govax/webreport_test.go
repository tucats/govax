package main

import (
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
		{webline.Problem{Kind: webline.ProblemTLS, Address: "192.0.2.7", Detail: "client sent an HTTP request to an HTTPS server"}, []string{
			"%GOVAX-W-WEBTLS, TLS handshake from 192.0.2.7 failed",
			"-GOVAX-I-REASON, the browser spoke plain HTTP to the HTTPS port",
		}},
		{webline.Problem{Kind: webline.ProblemTLS, Address: "192.0.2.7", Detail: "tls: something new"}, []string{
			"%GOVAX-W-WEBTLS, TLS handshake from 192.0.2.7 failed",
		}},
		{webline.Problem{Kind: webline.ProblemPending, Address: "192.0.2.7"}, []string{
			"%GOVAX-W-WEBBUSY, terminal refused to 192.0.2.7, too many connections waiting to log in",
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
