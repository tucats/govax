package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmserrors"
	"github.com/tucats/govax/internal/webline"
)

// The web listener's refusals and events told to the operator
// (docs/planning/PHASE-185 - console logins.md, D.16).
//
// The web listener refuses some requests for reasons that usually mean
// its configuration needs fixing (webline.Problem): a Host it doesn't
// know, a page from an origin it doesn't allow, a failed TLS handshake,
// its limits on connections waiting to log in. On a listener open to the
// internet most such requests are scanners', which the operator doesn't
// want shown, so by default the console shows none of them, and a
// headless system's log has them as it has the listener's other events.
// With --verbose, the operator is told of each as it happens, and of
// the listener's events (connections, logins, their ends), as govax's
// messages: an OPCOM message of the NETWORK class with someone logged in
// at OPA0:, else at the idle console, else on standard output
// (corevms's report.go). A headless system logs them, each line with
// the time.

// webProblemLines are p as govax's messages: a warning, with a second
// line saying why where that helps.
func webProblemLines(p webline.Problem) []string {
	switch p.Kind {
	case webline.ProblemHost:
		host := fmt.Sprintf("unknown host %q", p.Detail)
		if p.Detail == "" {
			host = "no host"
		}

		return []string{
			fmt.Sprintf("%%GOVAX-W-WEBHOST, web request for %s from %s", host, p.Address),
			"-GOVAX-I-REASON, the host is not in " + webHostsKey,
		}

	case webline.ProblemOrigin:
		origin := "origin " + p.Detail
		if p.Detail == "" {
			origin = "no origin"
		}

		return []string{
			fmt.Sprintf("%%GOVAX-W-WEBORIGIN, terminal for a page with %s refused to %s", origin, p.Address),
			"-GOVAX-I-REASON, the origin is not the server's own or in " + webOriginsKey,
		}

	case webline.ProblemTLS:
		lines := []string{fmt.Sprintf("%%GOVAX-W-WEBTLS, TLS handshake from %s failed", p.Address)}

		if reason := tlsReason(p.Detail); reason != "" {
			lines = append(lines, "-GOVAX-I-REASON, "+reason)
		}

		if vmserrors.CauseShown() {
			lines = append(lines, "-GOVAX-I-CAUSE, "+p.Detail)
		}

		return lines

	case webline.ProblemPending:
		return []string{fmt.Sprintf("%%GOVAX-W-WEBBUSY, terminal refused to %s, too many connections waiting to log in", p.Address)}

	case webline.ProblemConnections:
		return []string{
			fmt.Sprintf("%%GOVAX-W-WEBFULL, web connection from %s closed, too many connections", p.Address),
			"-GOVAX-I-REASON, the limits are " + webConnectionsKey + " and " + webConnectionsAddressKey,
		}
	}

	return []string{"%GOVAX-W-WEBREFUSED, " + p.String()}
}

// tlsReasons are what the commonest handshake failures mean, by a piece
// of Go's error text, in order; "" for one with no reason known.
var tlsReasons = []struct{ text, reason string }{
	{"does not look like a TLS handshake", "the client spoke something other than TLS"},
	{"bad certificate", "the client does not trust the server's certificate"},
	{"unknown certificate", "the client does not trust the server's certificate"},
	{"no cipher suite supported", "the client and server have no cipher suite in common"},
	{"protocol version not supported", "the client offered no TLS version the server takes"},
}

func tlsReason(detail string) string {
	for _, r := range tlsReasons {
		if strings.Contains(detail, r.text) {
			return r.reason
		}
	}

	return ""
}

// webEventLine is one of the listener's events as govax's message.
func webEventLine(text string) string { return "%GOVAX-I-WEBEVENT, " + text }

// webReports are the web listener's Event and Problem for a system with
// a console (webline.Config): with verbose, each told to the operator
// through sys (see above), out the fallback with no console to show it,
// its lines ended for the host terminal in raw mode; without, none, and
// the listener tells no one.
func webReports(sys *corevms.System, verbose bool, out io.Writer) (event func(string), problem func(webline.Problem)) {
	if !verbose {
		return nil, nil
	}

	fallback := func(lines []string) {
		_, _ = io.WriteString(out, strings.Join(lines, "\r\n")+"\r\n")
	}

	event = func(text string) { sys.PostOperatorReport([]string{webEventLine(text)}, fallback) }
	problem = func(p webline.Problem) { sys.PostOperatorReport(webProblemLines(p), fallback) }

	return event, problem
}

// headlessWebReports are the web listener's Event and Problem for a
// headless system, whose log is log (eventLog): its events logged, and
// its refusals, as Event lines by default (webline's), or with verbose
// as govax's messages, a line each.
func headlessWebReports(log func(string), verbose bool) (event func(string), problem func(webline.Problem)) {
	if !verbose {
		return log, nil
	}

	return log, func(p webline.Problem) {
		for _, line := range webProblemLines(p) {
			log(line)
		}
	}
}

// webCertificateLines are what the operator is told when the running web
// server takes up its certificate's files again (webline's reload.go):
// the certificate taken up, from path, or, with err, that a change in
// them couldn't be, and why. govax's own certificate, made again as it
// nears its end, is told as at the start.
func webCertificateLines(c *webline.Certificate, path string, err error) []string {
	if err != nil {
		lines := []string{
			fmt.Sprintf("%%GOVAX-W-CERTKEPT, web certificate %s not reloaded, old one kept", rms.QuoteHost(path)),
			"-GOVAX-I-REASON, " + webCertificateReason(err),
		}

		if vmserrors.CauseShown() {
			lines = append(lines, "-GOVAX-I-CAUSE, "+err.Error())
		}

		return lines
	}

	first := fmt.Sprintf("%%GOVAX-I-CERTRELOADED, web certificate reloaded from %s", rms.QuoteHost(path))
	if c.Made {
		first = fmt.Sprintf("%%GOVAX-I-CERTMADE, a new self-signed certificate for the web server was made in %s", path)
	}

	return []string{first, "-GOVAX-I-CERTIFICATE, certificate SHA-256 fingerprint " + c.Fingerprint}
}

// webCertificateReason is why a certificate's files couldn't be loaded,
// in words.
func webCertificateReason(err error) string {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "the certificate or its key is missing"
	case errors.Is(err, fs.ErrPermission):
		return "govax may not read the certificate or its key"
	case errors.Is(err, webline.ErrKeyExposed):
		return "the key file is open to others - chmod 600 it"
	}

	return "the files are not a certificate and its key in PEM"
}

// webCertificateReports is how the operator is told of a certificate
// taken up while the web server runs, or of one that couldn't be, whatever
// --verbose says: a change the operator made deserves an answer. With a
// console, through sys, out the fallback; on a headless system, to its
// log, a line each.
func webCertificateReports(sys *corevms.System, out io.Writer, log func(string)) func(lines []string) {
	if log != nil {
		return func(lines []string) {
			for _, line := range lines {
				log(line)
			}
		}
	}

	return func(lines []string) {
		sys.PostOperatorReport(lines, func(lines []string) {
			_, _ = io.WriteString(out, strings.Join(lines, "\r\n")+"\r\n")
		})
	}
}
