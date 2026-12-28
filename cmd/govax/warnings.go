package main

import (
	"fmt"
	"io"
	"time"

	"github.com/tucats/gopackages/app-cli/settings"
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/vmserrors"
)

// The operator's warnings at a multiuser system's start (docs/SECURITY.md,
// finding S1-10). Some of govax's defaults follow VMS, or a single user's
// convenience, where an open system wants another choice. Those that
// matter only once users can connect are told to the operator, with the
// key that changes them, each time such a system starts, beside the
// listeners' own lines (%GOVAX-W-INSECURE among them).

// startWarnings are the warnings for a system that listens (listening:
// an SSH or web port) with idle as vax.multiuser.idle's limit, host as
// vax.multiuser.host's value, and cause as vax.messages.cause's, as
// %GOVAX-W- lines. A system with the console alone has none.
//
// The cause's warning is finding S6-5's: the switch that adds Go's error
// text to messages, for finding a fault, is one for the whole of govax,
// so a remote user's messages carry the text too, and a host error's
// text names the host file.
func startWarnings(listening bool, idle time.Duration, host, cause bool) []string {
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

	if cause {
		lines = append(lines, fmt.Sprintf("%%GOVAX-W-CAUSEOPEN, %s is true: messages at every terminal, a remote user's "+
			"too, may include the host's error text, which can name host files", vmserrors.CauseSetting))
	}

	return lines
}

// unprivilegedNotice tells the operator of a system that listens that
// vax.multiuser.unprivileged is true (docs/SECURITY.md, finding S6-2).
// It is no warning: the key is the stricter choice. It is said because a
// refused account's user is told only "User authorization failure", as
// for a wrong password, and the operator needs the reason.
const unprivilegedNotice = "%GOVAX-I-UNPRIVILEGED, privileged accounts are refused remote logins\n" +
	"-GOVAX-I-REASON, " + corevms.MultiuserUnprivilegedSetting + " is true"

// startNotices are the informational lines for a system that listens,
// after its warnings: unprivilegedNotice when unprivileged, the key's
// value, is true.
func startNotices(listening, unprivileged bool) []string {
	if !listening || !unprivileged {
		return nil
	}

	return []string{unprivilegedNotice}
}

// writeStartWarnings writes this run's startWarnings to out, and then
// its startNotices.
func writeStartWarnings(out io.Writer) {
	listening := multiuser.listening()

	host, cause := settings.GetBool(corevms.MultiuserHostSetting), settings.GetBool(vmserrors.CauseSetting)

	for _, line := range startWarnings(listening, idleLimit(), host, cause) {
		fmt.Fprintln(out, line)
	}

	for _, line := range startNotices(listening, settings.GetBool(corevms.MultiuserUnprivilegedSetting)) {
		fmt.Fprintln(out, line)
	}
}
