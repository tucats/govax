package breakin

import (
	"net/netip"
	"strings"
)

// Sources by network (docs/SECURITY.md, findings S1-8 and S1-9).
//
// One IPv4 address is usually one host, or one network's gateway. One
// IPv6 host, though, is given a whole /64 network (its 2^64 addresses
// are a single LAN's), and can send from any of them. Counting such a
// host's failures by its address would let it try passwords for ever,
// a new address for each few tries, and hold every pending login slot
// alone. So an IPv6 address is counted as its /64 network, both by the
// listeners' limits on logins not yet made and by the break-in
// database. An IPv4 address, or an IPv6 address that holds one
// (::ffff:a.b.c.d), is counted as itself.

// IPv6Prefix is the length of the network an IPv6 address is counted
// as.
const IPv6Prefix = 64

// SourceAddress is the address that failures and pending logins from
// address are counted under: an IPv6 address's /64 network, written as
// the network's own address, "2001:db8:1:2::" (no "/64", which DCL would
// take for a qualifier in DELETE/INTRUSION_RECORD); an IPv4 address (an IPv6 one that holds one
// unmapped) as itself; anything that isn't an IP address (a terminal's
// "_OPA0:") as it is.
func SourceAddress(address string) string {
	addr, err := netip.ParseAddr(strings.TrimSuffix(strings.TrimPrefix(address, "["), "]"))
	if err != nil {
		return address
	}

	addr = addr.Unmap()
	if addr.Is4() {
		return addr.String()
	}

	prefix, err := addr.WithZone("").Prefix(IPv6Prefix)
	if err != nil {
		return address
	}

	return prefix.Addr().String()
}
