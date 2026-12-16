package main

import (
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/tucats/gopackages/app-cli/cli"
	"github.com/tucats/gopackages/app-cli/settings"
	"github.com/tucats/govax/internal/breakin"
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/webline"
)

// The web listener of a multiuser system (docs/planning/PHASE-179 - web
// terminal plan and server.md, Decision 7): --webserver [address:]port,
// or vax.web.port, starts it, beside or instead of the SSH listener
// (listener.go), and either makes govax a multiuser system
// (multiuserFromConfig). Its server is internal/webline's; this file
// supplies what it is given and starts and stops it with the SSH one.
//
// A browser's terminal gets VMS's login dialog (internal/logindialog),
// its tries checked by the break-in Checker the SSH listener shares
// (newChecker). Off the loopback the server speaks HTTPS (webtls.go).

// The web listener's configuration keys.
const (
	webPortKey    = "vax.web.port"
	webAddressKey = "vax.web.address"
)

// webserverOption is --webserver's entry in the grammar.
var webserverOption = cli.Option{
	LongName:             "webserver",
	Description:          "Run a multiuser system that web browsers log in to at [address:]port (with --multiuser, at another port)",
	ParameterDescription: "[address:]port",
	OptionType:           cli.StringType,
	Action: func(c *cli.Context) error {
		text, _ := c.String("webserver")

		host, port, err := parseListenAddress(text)
		if err == nil && port == 0 {
			err = errors.New("the port must be a number from 1 to 65535")
		}

		if err != nil {
			return noteOptionError(fmt.Errorf("--webserver %s: %w", text, err))
		}

		multiuser.webSet, multiuser.webHost, multiuser.webPort = true, host, port

		return nil
	},
}

// webKeys are the web listener's configuration keys, for configKeys.
func webKeys() []settings.Key {
	keys := []settings.Key{
		{Name: webPortKey, Kind: settings.Int, Validate: func(value string) error {
			if n, err := strconv.Atoi(strings.TrimSpace(value)); err != nil || n < 1 || n > 65535 {
				return errors.New("must be a port number from 1 to 65535")
			}

			return nil
		}},
		{Name: webAddressKey, Validate: func(value string) error { return checkHost(strings.TrimSpace(value)) }},
	}

	return append(keys, webTLSKeys()...)
}

// webListenAddress is where the web listener listens: --webserver's
// address if it named one, else vax.web.address, else the loopback; and
// its port.
func webListenAddress(host string, port int) string {
	if host == "" {
		host = strings.TrimSpace(settings.Get(webAddressKey))
	}

	if host == "" {
		host = defaultListenAddress
	}

	return net.JoinHostPort(host, strconv.Itoa(port))
}

// checkWebAddress is webAddressError for m's two listeners, at the
// addresses they will listen at, and the certificate's keys given in a
// pair (webtls.go), checked before the system boots.
func checkWebAddress(m multiuserOptions) error {
	ssh := ""
	if m.port != 0 {
		ssh = listenAddress(m.host, m.port)
	}

	if err := webAddressError(ssh, webListenAddress(m.webHost, m.webPort)); err != nil {
		return err
	}

	return webCertificatePairError()
}

// webAddressError refuses a web listener's address, web, that the SSH
// listener's, ssh ("" for none), would share: the same port at the same
// address, or at an address that is every address of the host.
func webAddressError(ssh, web string) error {
	webHost, webPort, err := net.SplitHostPort(web)
	if err != nil {
		return fmt.Errorf("the web server's address %s: %w", web, err)
	}

	if ssh != "" {
		if sshHost, sshPort, err := net.SplitHostPort(ssh); err == nil && sshPort == webPort && sameAddress(sshHost, webHost) {
			return fmt.Errorf("--webserver and --multiuser are both at port %s: give each a port of its own", webPort)
		}
	}

	return nil
}

// sameAddress reports whether two listeners at hosts a and b, on one
// port, would collide: unless both are IP addresses, different, and
// neither is the unspecified address (every address of the host), they
// might.
func sameAddress(a, b string) bool {
	ipA, ipB := net.ParseIP(a), net.ParseIP(b)
	if ipA == nil || ipB == nil {
		return true
	}

	return ipA.IsUnspecified() || ipB.IsUnspecified() || ipA.Equal(ipB)
}

// loopback reports whether host is a loopback address, or localhost.
func loopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}

	ip := net.ParseIP(host)

	return ip != nil && ip.IsLoopback()
}

// startWebIfSet starts the web listener of sys if the run has one
// (--webserver, vax.web.port): the browsers' terminal units made, their
// logins' tries checked by checker (newChecker), and the listening line
// written to out, a URL the operator can open. event and problem, if not
// nil, are told of the listener's events and of the requests it refuses
// (webline.Config, webreport.go). It returns nil, and no error, when the
// run has no web listener; a nil listener's close and wait do nothing.
func startWebIfSet(sys *corevms.System, checker *breakin.Checker, out io.Writer, event func(string), problem func(webline.Problem)) (*listener, error) {
	if !multiuser.webSet {
		return nil, nil
	}

	sys.SetWebUnits(maxUsers())

	address := webListenAddress(multiuser.webHost, multiuser.webPort)
	host, _, _ := net.SplitHostPort(address)

	cfg, err := webSecurity(host)
	if err != nil {
		return nil, err
	}

	cfg.Checker = checker

	limits := configuredLoginLimits()
	cfg.LoginGrace, cfg.MaxPending, cfg.MaxPendingPerAddress = limits.grace, limits.pending, limits.perAddress
	cfg.Announcement = sys.Announcement
	cfg.RetryLimit = int(sys.Sysgen.LGIRetryLim)
	cfg.RetryTimeout = time.Duration(sys.Sysgen.LGIRetryTmo) * time.Second
	cfg.Login = func(l *webline.Line) error { return sys.PostLogin(l, l.Username()) }
	cfg.Event = event
	cfg.Problem = problem

	srv, err := webline.New(cfg)
	if err != nil {
		return nil, err
	}

	l, err := net.Listen("tcp", address)
	if err != nil {
		return nil, fmt.Errorf("can't listen for web logins at %s: %w", address, err)
	}

	// The URL names the host as it was given (a listener at 0.0.0.0
	// reports itself as [::]), with the port the listener has.
	shown := l.Addr().String()
	if _, port, err := net.SplitHostPort(shown); err == nil {
		shown = net.JoinHostPort(host, port)
	}

	writeWebListening(out, shown, host, cfg.Certificate)

	ls := &listener{srv: srv, done: make(chan struct{})}

	go func() {
		defer close(ls.done)

		_ = srv.Serve(l)
	}()

	return ls, nil
}

// writeWebListening writes to out where the web listener listens, as the
// URL a browser opens; with HTTPS, the certificate's fingerprint (and
// that govax made it, first); off the loopback without HTTPS, a warning.
func writeWebListening(out io.Writer, addr, host string, cert *webline.Certificate) {
	scheme := "http"

	if cert != nil {
		scheme = "https"

		if cert.Made {
			fmt.Fprintf(out, "%%GOVAX-I-CERTMADE, a new self-signed certificate for the web server was made in %s\n", inRoot(webCertificateName))
		}
	}

	fmt.Fprintf(out, "%%GOVAX-I-LISTENING, listening for web logins at %s://%s/\n", scheme, addr)

	switch {
	case cert != nil:
		fmt.Fprintf(out, "-GOVAX-I-CERTIFICATE, certificate SHA-256 fingerprint %s\n", cert.Fingerprint)
	case !loopback(host):
		fmt.Fprintf(out, "%%GOVAX-W-INSECURE, the web server speaks plain HTTP at %s: passwords typed in a browser cross the network unencrypted unless a proxy in front of it speaks HTTPS\n", host)
	}
}
