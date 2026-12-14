package main

import (
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"os"
	"strings"

	"github.com/tucats/gopackages/app-cli/settings"
	"github.com/tucats/govax/internal/webline"
)

// HTTPS for the web listener (docs/planning/PHASE-180 - web login
// dialog.md, subtask 3; Phase 179's Decisions 5 and 9).
//
// A password typed in a browser crosses the network in the clear over
// plain HTTP. At a loopback address it never leaves the computer, so the
// server speaks plain HTTP there; at any other address it speaks HTTPS,
// with the operator's certificate (vax.web.certificate and vax.web.key)
// or one govax makes in the profile's root. vax.web.insecure lets a
// server off the loopback speak plain HTTP, for one behind a proxy that
// speaks HTTPS to the browsers; govax warns at start. A certificate the
// operator names makes the server speak HTTPS at the loopback too.

// The web listener's HTTPS keys.
const (
	webCertificateKey = "vax.web.certificate"
	webKeyKey         = "vax.web.key"
	webInsecureKey    = "vax.web.insecure"
	webHostsKey       = "vax.web.hosts"
	webOriginsKey     = "vax.web.origins"
	webProxyKey       = "vax.web.proxy"
)

// The certificate's and key's files in the root, when govax makes them.
const (
	webCertificateName = "web_certificate.pem"
	webKeyName         = "web_key.pem"
)

// webTLSKeys are the HTTPS keys, for webKeys.
func webTLSKeys() []settings.Key {
	return []settings.Key{
		{Name: webCertificateKey},
		{Name: webKeyKey},
		{Name: webInsecureKey, Kind: settings.Bool},
		{Name: webHostsKey, Validate: func(value string) error { _, err := parseWebHosts(value); return err }},
		{Name: webOriginsKey, Validate: func(value string) error { _, err := parseWebOrigins(value); return err }},
		{Name: webProxyKey, Validate: func(value string) error { _, err := parseWebProxies(value); return err }},
	}
}

// webList is a key's value as a list: its items separated by commas or
// blanks.
func webList(value string) []string {
	return strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' })
}

// parseWebHosts is vax.web.hosts: host names, each without a scheme,
// port, or path.
func parseWebHosts(value string) ([]string, error) {
	hosts := webList(value)

	for _, h := range hosts {
		if strings.ContainsAny(h, ":/[]@?#") {
			return nil, fmt.Errorf("%q is not a host name: give the name alone, as vax.example.com", h)
		}
	}

	return hosts, nil
}

// parseWebOrigins is vax.web.origins: origins, each a scheme (http or
// https), a host, and perhaps a port, with no path.
func parseWebOrigins(value string) ([]string, error) {
	origins := webList(value)

	for _, o := range origins {
		u, err := url.Parse(o)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" ||
			strings.TrimSuffix(u.Path, "/") != "" || u.RawQuery != "" || u.User != nil {
			return nil, fmt.Errorf("%q is not an origin: give a scheme and a host, as https://vax.example.com", o)
		}
	}

	return origins, nil
}

// parseWebProxies is vax.web.proxy: the addresses of the proxies in
// front of the server, each an IP address or a range (10.0.0.0/8).
func parseWebProxies(value string) ([]netip.Prefix, error) {
	var proxies []netip.Prefix

	for _, p := range webList(value) {
		if strings.Contains(p, "/") {
			prefix, err := netip.ParsePrefix(p)
			if err != nil {
				return nil, fmt.Errorf("%q is not an address range: give one as 10.0.0.0/8", p)
			}

			proxies = append(proxies, prefix.Masked())

			continue
		}

		a, err := netip.ParseAddr(p)
		if err != nil {
			return nil, fmt.Errorf("%q is not an IP address", p)
		}

		a = a.Unmap()
		proxies = append(proxies, netip.PrefixFrom(a, a.BitLen()))
	}

	return proxies, nil
}

// webUsesTLS reports whether the web server listening at host speaks
// HTTPS: when the operator names a certificate, or off the loopback
// unless vax.web.insecure says otherwise.
func webUsesTLS(host string) bool {
	if strings.TrimSpace(settings.Get(webCertificateKey)) != "" {
		return true
	}

	return !loopback(host) && !settings.GetBool(webInsecureKey)
}

// webCertificatePaths are the certificate's and key's files, and whether
// they are govax's own (made and remade by govax) rather than the
// operator's. The operator names both or neither.
func webCertificatePaths() (certPath, keyPath string, ours bool, err error) {
	certPath, keyPath = strings.TrimSpace(settings.Get(webCertificateKey)), strings.TrimSpace(settings.Get(webKeyKey))

	if err := webCertificatePairError(); err != nil {
		return "", "", false, err
	}

	if certPath == "" {
		certPath, keyPath, ours = inRoot(webCertificateName), inRoot(webKeyName), true
	}

	if certPath, err = fromRoot(certPath); err == nil {
		keyPath, err = fromRoot(keyPath)
	}

	return certPath, keyPath, ours, err
}

// webHostNames are the host names, besides IP addresses and localhost,
// that the server answers to: this computer's name (and its first part),
// the listening address if it is a name, and vax.web.hosts.
func webHostNames(listenHost string) []string {
	var names []string

	add := func(name string) {
		if name == "" || net.ParseIP(name) != nil || strings.EqualFold(name, "localhost") {
			return
		}

		for _, n := range names {
			if strings.EqualFold(n, name) {
				return
			}
		}

		names = append(names, name)
	}

	if h, err := os.Hostname(); err == nil {
		add(h)
		add(strings.SplitN(h, ".", 2)[0])
	}

	add(listenHost)

	hosts, _ := parseWebHosts(settings.Get(webHostsKey))
	for _, h := range hosts {
		add(h)
	}

	return names
}

// webCertificateNames are the names a certificate govax makes holds: the
// loopback's, the listening address if it is a specific one, and
// webHostNames.
func webCertificateNames(listenHost string) []string {
	names := []string{"localhost", "127.0.0.1", "::1"}

	if ip := net.ParseIP(listenHost); ip != nil && !ip.IsUnspecified() && !ip.IsLoopback() {
		names = append(names, ip.String())
	}

	return append(names, webHostNames(listenHost)...)
}

// webSecurity is the server's Config as HTTPS and the keys make it: its
// certificate (nil for plain HTTP), host names, origins, and proxies.
func webSecurity(listenHost string) (webline.Config, error) {
	var cfg webline.Config

	origins, err := parseWebOrigins(settings.Get(webOriginsKey))
	if err != nil {
		return cfg, fmt.Errorf("%s: %w", webOriginsKey, err)
	}

	proxies, err := parseWebProxies(settings.Get(webProxyKey))
	if err != nil {
		return cfg, fmt.Errorf("%s: %w", webProxyKey, err)
	}

	cfg.Hosts, cfg.Origins, cfg.Proxies = webHostNames(listenHost), origins, proxies

	if !webUsesTLS(listenHost) {
		return cfg, nil
	}

	certPath, keyPath, ours, err := webCertificatePaths()
	if err != nil {
		return cfg, err
	}

	if cfg.Certificate, err = webline.LoadCertificate(certPath, keyPath, webCertificateNames(listenHost), ours); err != nil {
		return cfg, err
	}

	return cfg, nil
}

// webCertificatePairError refuses a certificate named without its key,
// or a key without its certificate, before the system boots.
func webCertificatePairError() error {
	certPath, keyPath := strings.TrimSpace(settings.Get(webCertificateKey)), strings.TrimSpace(settings.Get(webKeyKey))
	if (certPath == "") != (keyPath == "") {
		return fmt.Errorf("%s and %s name a certificate and its key: give both, or neither for govax's own",
			webCertificateKey, webKeyKey)
	}

	return nil
}
