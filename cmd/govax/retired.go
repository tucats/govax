package main

import (
	"fmt"
	"io"
	"net"
	"strings"

	"github.com/tucats/gopackages/app-cli/settings"
	"github.com/tucats/govax/internal/vmserrors"
)

// What a multiuser system's start used to be (docs/planning/PHASE-187 -
// starting a multiuser system.md). Until Phase 187, --multiuser took the
// SSH listener's [address:]port (0 for the console alone), --webserver
// the web listener's, and the keys vax.multiuser.port and vax.web.port
// made a profile's system a multiuser one with no options. Now
// --multiuser is a switch, --ssh and --web give the listeners, and
// vax.multiuser.default, vax.multiuser.ssh, and vax.multiuser.web are the
// profile's. A command line or a profile written for the old way is told
// what changed, rather than quietly starting another kind of system.

// retiredOptionError is the refusal of a command line, args (govax's
// arguments, without the program's name), that uses an option the way it
// was used before Phase 187: --multiuser with a port after it, or after
// an equals sign anything but true or false, and --webserver. It returns
// nil for any other command line. It is checked before the options are
// parsed: --multiuser 2222 would otherwise be --multiuser and a DCL
// command "2222", and --multiuser=0 single-user govax.
func retiredOptionError(args []string) error {
	for i, arg := range args {
		name, value, hasValue := strings.Cut(arg, "=")

		switch name {
		case "--multiuser":
			if !hasValue {
				if i+1 >= len(args) {
					continue
				}

				value = args[i+1]
				if _, _, err := parseListenAddress(value); err != nil {
					continue
				}
			} else if isBooleanWord(value) {
				continue
			}

			if _, port, err := parseListenAddress(value); err == nil && port == 0 {
				return fmt.Errorf("--multiuser takes no value: --multiuser alone is the system with the console alone " +
					"that --multiuser 0 was")
			}

			return fmt.Errorf("--multiuser takes no value: for SSH logins at %s, give --multiuser --ssh %s", value, value)

		case "--webserver":
			if !hasValue && i+1 < len(args) {
				value = args[i+1]
			}

			if value == "" {
				value = "[address:]port"
			}

			return fmt.Errorf("--webserver is now --web, for a multiuser system: give --multiuser --web %s", value)
		}
	}

	return nil
}

// isBooleanWord reports whether value is a word --multiuser=VALUE takes:
// true or false, or t, f, yes, no, y, n. The options library takes 1 and
// 0 too, but --multiuser=0 was the console alone before Phase 187.
func isBooleanWord(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "true", "false", "t", "f", "yes", "no", "y", "n":
		return true
	}

	return false
}

// The keys retired by Phase 187.
const (
	retiredPortKey       = "vax.multiuser.port"
	retiredAddressKey    = "vax.multiuser.address"
	retiredWebPortKey    = "vax.web.port"
	retiredWebAddressKey = "vax.web.address"
)

// retiredKeys are the keys govax no longer reads, in the order they are
// told, each with what replaced it (a -GOVAX-I-REASON line).
var retiredKeys = []struct{ name, reason string }{
	{retiredPortKey, "vax.multiuser.default and vax.multiuser.ssh replace it"},
	{retiredAddressKey, "the address is now part of vax.multiuser.ssh"},
	{retiredWebPortKey, "vax.multiuser.default and vax.multiuser.web replace it"},
	{retiredWebAddressKey, "the address is now part of vax.multiuser.web"},
}

// retiredKeyNoticed is true once this run has told the operator of the
// profile's retired keys, so that auditConfig doesn't list them again
// among the keys it doesn't know.
var retiredKeyNoticed bool

// isRetiredKey reports whether key is one of retiredKeys.
func isRetiredKey(key string) bool {
	for _, k := range retiredKeys {
		if strings.EqualFold(k.name, key) {
			return true
		}
	}

	return false
}

// retiredKeyLines are the lines that tell of the retired keys in a
// profile whose keys get returns ("" for a key not set): for each, a
// %GOVAX-W-KEYRETIRED line and what replaced it, then a %GOVAX-I-KEYSET
// line for each new key and value the profile needs to start the
// system it started before, one it doesn't have already.
func retiredKeyLines(get func(string) string) []string {
	var lines []string

	for _, k := range retiredKeys {
		if strings.TrimSpace(get(k.name)) != "" {
			lines = append(lines, "%"+vmserrors.Wrap(vmserrors.GOVAX_KEYRETIRED, vmserrors.Reason(k.reason), k.name).Error())
		}
	}

	if len(lines) == 0 {
		return nil
	}

	for _, set := range retiredReplacements(get) {
		lines = append(lines, "%"+vmserrors.New(vmserrors.GOVAX_KEYSET, set).Error())
	}

	return lines
}

// retiredReplacements are the KEY=VALUE settings that would start the
// system the retired keys in get started: a port key, of either
// listener, made the profile's system a multiuser one
// (vax.multiuser.default), and a port other than 0, with its address
// key's address, was the listener's [address:]port. A new key the
// profile has already is left alone.
func retiredReplacements(get func(string) string) []string {
	var sets []string

	add := func(key, value string) {
		if strings.TrimSpace(get(key)) != "" {
			return
		}

		for _, set := range sets {
			if strings.HasPrefix(set, key+"=") {
				return
			}
		}

		sets = append(sets, key+"="+value)
	}

	for _, listener := range []struct{ port, address, key string }{
		{retiredPortKey, retiredAddressKey, sshKey},
		{retiredWebPortKey, retiredWebAddressKey, webKey},
	} {
		port := strings.TrimSpace(get(listener.port))
		if port == "" {
			continue
		}

		add(defaultKey, "true")

		if port == "0" {
			continue
		}

		if address := strings.TrimSpace(get(listener.address)); address != "" {
			port = net.JoinHostPort(address, port)
		}

		add(listener.key, port)
	}

	return sets
}

// writeRetiredKeys tells w of the profile's retired keys, as a console
// run starts.
func writeRetiredKeys(w io.Writer) {
	for _, line := range retiredKeyLines(settings.Get) {
		fmt.Fprintln(w, line)
	}

	retiredKeyNoticed = true
}
