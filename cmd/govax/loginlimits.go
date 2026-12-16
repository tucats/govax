package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/tucats/gopackages/app-cli/settings"
	"github.com/tucats/govax/internal/sshline"
)

// The limits on logins not yet made (docs/SECURITY.md, finding S1-8).
//
// Each listener allows so many connections between their accept and
// their login (vax.multiuser.pending), so many of them from one address
// or, for IPv6, one /64 network (vax.multiuser.pending.address), each for
// so many seconds (vax.multiuser.grace). The SSH and web listeners each
// have their own count, with the same limits. A connection past a limit
// is closed at once; users already logged in are never affected. The
// defaults are sshline's and webline's; a site whose users share one
// address (a company's gateway) raises the second, and a site under a
// flood lowers the first and the grace and rate-limits at its firewall.

// The keys' bounds.
const (
	maxPending         = 1000
	minGrace           = 10
	maxGrace           = 600
	maxAccountFailures = 1000
)

// loginLimits is the configuration's limits for the listeners: the
// grace, the most pending connections, and the most from one source.
// An unset key is the listeners' default; a value out of its bounds is
// refused by the key's validator when it is set, and taken as unset
// here.
type loginLimits struct {
	grace      time.Duration
	pending    int
	perAddress int
}

// configuredLoginLimits reads the keys.
func configuredLoginLimits() loginLimits {
	limits := loginLimits{
		grace:      sshline.DefaultLoginGrace,
		pending:    sshline.DefaultMaxPending,
		perAddress: sshline.DefaultMaxPendingPerAddress,
	}

	if n, ok := intSetting(pendingKey, 1, maxPending); ok {
		limits.pending = n
	}

	if n, ok := intSetting(pendingAddressKey, 1, maxPending); ok {
		limits.perAddress = n
	}

	if n, ok := intSetting(graceKey, minGrace, maxGrace); ok {
		limits.grace = time.Duration(n) * time.Second
	}

	return limits
}

// accountFailures is vax.multiuser.account.failures: the failures an
// account may have from every address together before its remote logins
// are refused for a while (breakin.Rules.AccountLimit); 0, the default,
// for no such limit (docs/SECURITY.md, finding S1-9).
func accountFailures() int {
	n, _ := intSetting(accountFailuresKey, 0, maxAccountFailures)

	return n
}

// intSetting is key's value as a whole number from low to high, and
// whether it is set to one.
func intSetting(key string, low, high int) (int, bool) {
	n, err := strconv.Atoi(strings.TrimSpace(settings.Get(key)))
	if err != nil || n < low || n > high {
		return 0, false
	}

	return n, true
}

// rangeValidator is a key's check that its value is a whole number from
// low to high.
func rangeValidator(low, high int) func(string) error {
	return func(value string) error {
		if n, err := strconv.Atoi(strings.TrimSpace(value)); err != nil || n < low || n > high {
			return fmt.Errorf("must be a number from %d to %d", low, high)
		}

		return nil
	}
}
