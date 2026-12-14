package main

import (
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"

	"github.com/tucats/gopackages/app-cli/cli"
	"github.com/tucats/gopackages/app-cli/settings"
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
// Until Phase 180 there is no login dialog, so every terminal connection
// is refused with NOTYET, and the listener listens only at a loopback
// address, since HTTPS comes with Phase 180 too.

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
	return []settings.Key{
		{Name: webPortKey, Kind: settings.Int, Validate: func(value string) error {
			if n, err := strconv.Atoi(strings.TrimSpace(value)); err != nil || n < 1 || n > 65535 {
				return errors.New("must be a port number from 1 to 65535")
			}

			return nil
		}},
		{Name: webAddressKey, Validate: func(value string) error { return checkHost(strings.TrimSpace(value)) }},
	}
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
// addresses they will listen at.
func checkWebAddress(m multiuserOptions) error {
	ssh := ""
	if m.port != 0 {
		ssh = listenAddress(m.host, m.port)
	}

	return webAddressError(ssh, webListenAddress(m.webHost, m.webPort))
}

// webAddressError refuses a web listener's address, web, that the SSH
// listener's, ssh ("" for none), would share (the same port at the same
// address, or at an address that is every address of the host), or that
// isn't a loopback address: until HTTPS (Phase 180), a password typed in
// a browser would cross the network in the clear (Decision 9).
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

	if !loopback(webHost) {
		return fmt.Errorf("the web server listens only at a loopback address (127.0.0.1, ::1, localhost) until HTTPS is available, not %s", webHost)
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
// (--webserver, vax.web.port): the browsers' terminal units made, and the
// listening line written to out, a URL the operator can open. event, if
// not nil, is told of the listener's events. It returns nil, and no
// error, when the run has no web listener; a nil listener's close and
// wait do nothing.
func startWebIfSet(sys *corevms.System, out io.Writer, event func(string)) (*listener, error) {
	if !multiuser.webSet {
		return nil, nil
	}

	sys.SetWebUnits(maxUsers())

	srv, err := webline.New(webline.Config{
		Login: func(l *webline.Line) error { return sys.PostLogin(l, l.Username()) },
		Event: event,
	})
	if err != nil {
		return nil, err
	}

	address := webListenAddress(multiuser.webHost, multiuser.webPort)

	l, err := net.Listen("tcp", address)
	if err != nil {
		return nil, fmt.Errorf("can't listen for web logins at %s: %w", address, err)
	}

	fmt.Fprintf(out, "%%GOVAX-I-LISTENING, listening for web logins at http://%s/\n", l.Addr())

	ls := &listener{srv: srv, done: make(chan struct{})}

	go func() {
		defer close(ls.done)

		_ = srv.Serve(l)
	}()

	return ls, nil
}
