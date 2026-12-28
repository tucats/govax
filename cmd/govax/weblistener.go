package main

import (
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
// terminal plan and server.md, Decision 7): --web [address:]port, or
// vax.multiuser.web, starts it in a multiuser system, beside or instead
// of the SSH listener (listener.go; docs/planning/PHASE-187 - starting a
// multiuser system.md). Its server is internal/webline's; this file
// supplies what it is given and starts and stops it with the SSH one.
//
// A browser's terminal gets VMS's login dialog (internal/logindialog),
// its tries checked by the break-in Checker the SSH listener shares
// (newChecker). Off the loopback the server speaks HTTPS (webtls.go).

// webOption is --web's entry in the grammar. Port 0 is no web listener,
// whatever vax.multiuser.web says.
var webOption = cli.Option{
	LongName:             "web",
	Description:          "With --multiuser, let users log in from a web browser at [address:]port (0 for none)",
	ParameterDescription: "[address:]port",
	OptionType:           cli.StringType,
	Action: func(c *cli.Context) error {
		text, _ := c.String("web")

		host, port, err := parseListenAddress(text)
		if err != nil {
			return noteOptionError(fmt.Errorf("--web %s: %w", text, err))
		}

		multiuser.webGiven, multiuser.webHost, multiuser.webPort = true, host, port

		return nil
	},
}

// webKeys are the web listener's configuration keys, for configKeys:
// its certificate's (its address and port are vax.multiuser.web,
// multiuser.go's).
func webKeys() []settings.Key {
	return append(webTLSKeys(), webConnectionKeys()...)
}

// The keys that limit the web server's connections that aren't a
// terminal's (docs/SECURITY.md, finding S6-8): in all, and from one
// address. The terminals' own limits are the listeners' pending limits
// (loginlimits.go).
const (
	webConnectionsKey        = "vax.web.connections"
	webConnectionsAddressKey = "vax.web.connections.address"

	// maxWebConnections bounds both keys: more connections than this
	// are more than a host gives one process to hold.
	maxWebConnections = 10000
)

// webConnectionKeys are the connection limits' keys, for webKeys.
func webConnectionKeys() []settings.Key {
	return []settings.Key{
		{Name: webConnectionsKey, Kind: settings.Int, Validate: rangeValidator(1, maxWebConnections)},
		{Name: webConnectionsAddressKey, Kind: settings.Int, Validate: rangeValidator(1, maxWebConnections)},
	}
}

// webConnectionLimits are the limits the keys give: 0 for a key that is
// unset, or out of its bounds, which is the server's default.
func webConnectionLimits() (all, perAddress int) {
	all, _ = intSetting(webConnectionsKey, 1, maxWebConnections)
	perAddress, _ = intSetting(webConnectionsAddressKey, 1, maxWebConnections)

	return all, perAddress
}

// webListenAddress is where the web listener listens: the address --web
// or vax.multiuser.web named, else the loopback; and its port.
func webListenAddress(host string, port int) string {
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
			return fmt.Errorf("--web and --ssh are both at port %s: give each a port of its own", webPort)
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
// (--web, vax.multiuser.web): the browsers' terminal units made, their
// logins' tries checked by checker (newChecker), and the listening line
// written to out, a URL the operator can open. event and problem, if not
// nil, are told of the listener's events and of the requests it refuses
// (webline.Config, webreport.go). certificate, if not nil, is given the
// lines that tell of the certificate taken up again while the server
// runs (webCertificateLines). It returns nil, and no error, when the run
// has no web listener; a nil listener's close and wait do nothing.
func startWebIfSet(sys *corevms.System, checker *breakin.Checker, out io.Writer, event func(string), problem func(webline.Problem),
	certificate func(lines []string),
) (*listener, error) {
	if multiuser.webPort == 0 {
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
	cfg.MaxConnections, cfg.MaxConnectionsPerAddress = webConnectionLimits()
	cfg.Announcement = sys.Announcement
	cfg.RetryLimit = int(sys.Sysgen.LGIRetryLim)
	cfg.RetryTimeout = time.Duration(sys.Sysgen.LGIRetryTmo) * time.Second
	cfg.Login = func(l *webline.Line) error { return sys.PostLogin(l, l.Username()) }
	cfg.Event = event
	cfg.Problem = problem

	if cfg.Certificate != nil && certificate != nil {
		path := cfg.Certificate.CertificatePath()
		cfg.CertificateReloaded = func(c *webline.Certificate, err error) {
			certificate(webCertificateLines(c, path, err))
		}
	}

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
