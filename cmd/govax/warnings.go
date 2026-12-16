package main

import (
	"fmt"
	"io"
	"time"

	"github.com/tucats/gopackages/app-cli/settings"
	"github.com/tucats/govax/internal/corevms"
)

// The operator's warnings at a multiuser system's start (docs/SECURITY.md,
// finding S1-10). Some of govax's defaults follow VMS, or a single user's
// convenience, where an open system wants another choice. Those that
// matter only once users can connect are told to the operator, with the
// key that changes them, each time such a system starts, beside the
// listeners' own lines (%GOVAX-W-INSECURE among them).

// startWarnings are the warnings for a system that listens (listening:
// an SSH or web port) with idle as vax.multiuser.idle's limit and host
// as vax.multiuser.host's value, as %GOVAX-W- lines. A system with the
// console alone has none.
func startWarnings(listening bool, idle time.Duration, host bool) []string {
	if !listening {
		return nil
	}

	var lines []string

	if idle == 0 {
		lines = append(lines, fmt.Sprintf("%%GOVAX-W-NOIDLE, %s is 0: a session left logged in stays logged in; "+
			"set it to the minutes after which an idle user is logged out", idleKey))
	}

	if host {
		lines = append(lines, fmt.Sprintf("%%GOVAX-W-HOSTOPEN, %s is true: users who log in remotely may use the host's "+
			"files and programs as their privileges allow", corevms.MultiuserHostSetting))
	}

	return lines
}

// writeStartWarnings writes this run's startWarnings to out.
func writeStartWarnings(out io.Writer) {
	listening := multiuser.port != 0 || multiuser.webSet

	for _, line := range startWarnings(listening, idleLimit(), settings.GetBool(corevms.MultiuserHostSetting)) {
		fmt.Fprintln(out, line)
	}
}
