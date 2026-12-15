package corevms

import (
	"fmt"
	"strings"
	"time"

	"github.com/tucats/govax/internal/lnm"
	"github.com/tucats/govax/internal/vmsdef"
)

// SYSMAN's SHUTDOWN NODE (docs/planning/PHASE-184 - web terminal
// milestone.md, Decision 3; testdata/fit184's README has what VMS 7.1
// showed).
//
// SYSMAN checks the command (internal/sysman's shutdown.go) and DCL makes
// the countdown a subprocess of the process that asked, as VMS's
// SHUTDOWN.COM runs in one (USERNAME_1, so SHOW SYSTEM lists it); STOP,
// or the session's logout, deletes the subprocess and so cancels the
// shutdown, as on VMS. This file is what the subprocess does to the
// system along the way:
//
//   - SHUTDOWN$TIME, an executive-mode name in the system table, says
//     when the shutdown is due (DefineShutdownTime);
//   - a warning goes to every terminal at once, then each time the
//     minutes left halve (12, 6, 3, 2, 1, 0), a minute apart at the
//     least (NextShutdownWarning), as REPLY/ALL/SHUTDOWN/BELL sends it,
//     from the subprocess's user "at NODE Batch" (WarnOfShutdown);
//   - from 6 minutes, logins are disabled for all but operators, the
//     interactive limit set to 0 (the caller, before that warning);
//   - at 0, the audit server's alarm and OPCOM's word that the operator
//     asked for the shutdown (ShutdownMessages), and the shutdown govax
//     has (RequestNodeShutdown, then shutdown.go's path, which ends
//     with the console's "SYSTEM SHUTDOWN COMPLETE" line).
//
// Cancelling leaves SHUTDOWN$TIME and the interactive limit as they
// were, as VMS's did (the probe's second and third runs).

// ShutdownComplete is the console's last line after SHUTDOWN NODE's
// shutdown, as VMS 7.1 wrote it at OPA0: (H03).
const ShutdownComplete = "\tSYSTEM SHUTDOWN COMPLETE - use console to halt system"

// shutdownLogoffMinutes is where the warnings start asking users to log
// off, and the logins are disabled.
const shutdownLogoffMinutes = 6

// LogoffMinutes reports whether a warning at minutes left asks users to
// log off, logins being disabled from then on.
func LogoffMinutes(minutes int) bool { return minutes <= shutdownLogoffMinutes }

// NextShutdownWarning is the minutes left at the warning after one at
// left: half of left, rounded down, gone by, a minute at the least
// (12, 6, 3, 2, 1, 0; and 2, 1, 0). The probe saw 12 and 6, and 2, 1,
// and 0; between 6 and 0 from more than 2 it is unconfirmed. 0 has no
// next, -1.
func NextShutdownWarning(left int) int {
	if left <= 0 {
		return -1
	}

	return left - max(left/2, 1)
}

// ShutdownWarningText is the text of the warning at minutes left, under
// the broadcast's header: VMS 7.1's sentence, "later" for no
// /REBOOT_TIME, "Please log off node NODE." from 6 minutes, and the
// reason on a line of its own (none for no /REASON, unconfirmed).
func ShutdownWarningText(node string, minutes int, rebootTime, reason string) string {
	unit := "minutes"
	if minutes == 1 {
		unit = "minute"
	}

	if rebootTime == "" {
		rebootTime = "later"
	}

	text := fmt.Sprintf("%s will shut down in %d %s; back up %s.", node, minutes, unit, rebootTime)

	if LogoffMinutes(minutes) {
		text += "  Please log off node " + node + "."
	}

	if reason != "" {
		text += "\n" + reason
	}

	return text
}

// WarnOfShutdown sends the warning at minutes left to every terminal,
// as REPLY/ALL/SHUTDOWN/BELL, from env's user at "NODE Batch", the
// terminal VMS 7.1's header named for its shutdown's subprocess.
func (env *Environment) WarnOfShutdown(minutes int, rebootTime, reason string) error {
	return env.Reply(ReplyRequest{
		Text:     ShutdownWarningText(env.NodeName, minutes, rebootTime, reason),
		All:      true,
		Bell:     true,
		Shutdown: true,
		From:     env.NodeName + " Batch",
	})
}

// DefineShutdownTime defines SHUTDOWN$TIME, in the system table at
// executive mode, as at, a VMS time: "14-DEC-2026 22:29:36.88".
func (env *Environment) DefineShutdownTime(at uint64) error {
	text, _ := formatVMSTime(at, false)

	_, err := env.Logicals.Define(lnm.SystemTableName, "SHUTDOWN$TIME", lnm.Executive, 0,
		[]lnm.Equivalence{{Value: strings.TrimSpace(text)}})

	return err
}

// ShutdownAt is the VMS time minutes from now by env's clock: when a
// shutdown asked for now is due.
func (env *Environment) ShutdownAt(minutes int) uint64 {
	return env.Clock() + uint64(minutes)*60*vmsdef.TicksPerSecond
}

// ShutdownMessages are OPCOM's messages at a shutdown's 0, in VMS 7.1's
// order (H03): the audit server's alarm that it is shutting down, with
// env's PID and username, and from env's user, that env's process asked
// for the node's shutdown.
func (env *Environment) ShutdownMessages() {
	stamp, _ := formatVMSTime(env.Clock(), false)
	field := func(label, value string) string { return fmt.Sprintf("%-26s%s", label+":", value) }

	env.opcomSend(opcClassSecurity, nil,
		"Message from user AUDIT$SERVER on "+env.NodeName,
		fmt.Sprintf("Security alarm (SECURITY) and security audit (SECURITY) on %s, system id: 0", env.NodeName),
		field("Auditable event", "Audit server shutting down"),
		field("Event time", stamp),
		field("PID", fmt.Sprintf("%-16s", fmt.Sprintf("%08X", env.Process.PID))),
		field("Username", fmt.Sprintf("%-16s", env.Process.Username)))

	env.opcomSend(opcClassCentral, nil, "Message "+env.requesterLine(),
		env.Process.Name+", "+env.NodeName+" shutdown was requested by the operator.")

	env.System.nodeShutdown.requested = true
}

// nodeShutdownState is a SHUTDOWN NODE's shutdown, once its countdown
// has reached 0.
type nodeShutdownState struct {
	// requested is set once ShutdownMessages has said the operator asked
	// for it: OperatorShutdown doesn't say so again.
	requested bool

	// on is set by RequestNodeShutdown; skipSite is /NOINVOKE_SYSHUTDOWN.
	on, skipSite bool
}

// RequestNodeShutdown asks for the shutdown at a SHUTDOWN NODE's 0:
// RequestShutdown's, with the differences the node's has (see
// NodeShutdown). invokeSite is /INVOKE_SYSHUTDOWN.
func (sys *System) RequestNodeShutdown(invokeSite bool) {
	sys.nodeShutdown.on, sys.nodeShutdown.skipSite = true, !invokeSite
	sys.RequestShutdown()
}

// NodeShutdown reports whether the shutdown under way is a SHUTDOWN
// NODE's, and if so whether SYS$MANAGER:SYSHUTDWN.COM runs
// (/INVOKE_SYSHUTDOWN). A node's shutdown tells the sessions nothing
// more (they have had the 0-minute warning) and ends with the console's
// ShutdownComplete.
func (sys *System) NodeShutdown() (node, invokeSite bool) {
	return sys.nodeShutdown.on, !sys.nodeShutdown.skipSite
}

// ShutdownMinute is how long a minute of SHUTDOWN NODE's countdown is,
// in the host's time: a minute, unless a test has made it shorter.
func (sys *System) ShutdownMinute() time.Duration {
	if sys.shutdownMinute > 0 {
		return sys.shutdownMinute
	}

	return time.Minute
}

// SetShutdownMinute makes SHUTDOWN NODE's minute d long, for a test.
func (sys *System) SetShutdownMinute(d time.Duration) { sys.shutdownMinute = d }
