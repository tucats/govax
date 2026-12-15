package sysman

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/dcl"
	"github.com/tucats/govax/internal/lnm"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// SHUTDOWN NODE (docs/planning/PHASE-184 - web terminal milestone.md,
// Decision 3).
//
// On VMS, SYSMAN's SHUTDOWN NODE runs SYS$SYSTEM:SHUTDOWN.COM for the
// node, in a subprocess of the process that asked (testdata/fit184: the
// subprocess H184_1 of the session H184). The subprocess warns the
// users on a schedule, disables logins at 6 minutes, and at 0 shuts the
// system down. SYSMAN itself only checks the command and says the
// request was sent:
//
//	%SYSMAN-I-SHUTDOWN, SHUTDOWN request sent to node SIMVAX
//
// Without the privileges SHUTDOWN.COM needs (SETPRV, or every one of
// CMKRNL, EXQUOTA, LOG_IO, OPER, SYSNAM, SYSPRV, TMPMBX, and WORLD), VMS
// 7.1's SYSMAN answered at once, the probe's H01:
//
//	%SYSMAN-I-NODERR, error returned from node SIMVAX
//	-SYSTEM-F-NOPRIV, insufficient privilege or object protection violation
//
// And with the system logical name SHUTDOWN$MINIMUM_MINUTES greater than
// /MINUTES_TO_SHUTDOWN, it said the request was sent, and nothing
// followed: the procedure refused it where no one saw. govax does the
// same. The countdown itself is the Shutdown callback's: DCL's
// (dclshell's nodeshutdown.go), which knows the process machinery.

// ShutdownRequest is what SHUTDOWN NODE asks of the Shutdown callback.
type ShutdownRequest struct {
	// Minutes is /MINUTES_TO_SHUTDOWN: how long until the shutdown.
	Minutes int

	// Reason is /REASON's text, "" for none; RebootTime is
	// /REBOOT_TIME's, "" for none (the warnings then say "later").
	Reason, RebootTime string

	// InvokeSyshutdown is /INVOKE_SYSHUTDOWN, the default: the site's
	// SYS$MANAGER:SYSHUTDWN.COM runs at the shutdown.
	InvokeSyshutdown bool
}

// shutdownPrivileges are the privileges SHUTDOWN NODE needs, all of
// them, unless the process has SETPRV (the System Manager's Manual).
var shutdownPrivileges = []string{"CMKRNL", "EXQUOTA", "LOG_IO", "OPER", "SYSNAM", "SYSPRV", "TMPMBX", "WORLD"}

// minimumMinutesName is the system logical name that sets the least
// /MINUTES_TO_SHUTDOWN a shutdown may give.
const minimumMinutesName = "SHUTDOWN$MINIMUM_MINUTES"

// maxShutdownMinutes is the most minutes govax takes: a value larger
// than a longword's is no number SYSMAN could have read (govax's
// bound; VMS's wasn't tried).
const maxShutdownMinutes = 1<<31 - 1

// shutdownNode is SHUTDOWN NODE (see above).
func (u *Utility) shutdownNode(r *dcl.Result) error {
	if !u.mayShutDown() {
		u.message("SYSMAN", "NODERR", u.Node)
		u.cause(vmsdef.Symbols["SS$_NOPRIV"], "-")

		return nil
	}

	req := ShutdownRequest{
		Reason:           strings.TrimSpace(r.String("REASON")),
		RebootTime:       strings.TrimSpace(r.String("REBOOT_TIME")),
		InvokeSyshutdown: !r.Negated("INVOKE_SYSHUTDOWN"),
	}

	if r.Present("MINUTES_TO_SHUTDOWN") {
		n, err := strconv.ParseInt(strings.TrimSpace(r.String("MINUTES_TO_SHUTDOWN")), 10, 64)
		if err != nil || n < 0 || n > maxShutdownMinutes {
			u.cliError("IVVALU", r.String("MINUTES_TO_SHUTDOWN"))

			return nil
		}

		req.Minutes = int(n)
	}

	// Under the minimum, the request is "sent" and refused unseen (H01).
	if least, ok := u.minimumMinutes(); ok && req.Minutes < least {
		u.message("SYSMAN", "SHUTDOWN", u.Node)

		return nil
	}

	if u.Shutdown == nil {
		fmt.Fprintf(u.Out, "%%%s\n", vmserrors.New(vmserrors.GOVAX_ONLYMULTI, "SHUTDOWN NODE"))

		return nil
	}

	if err := u.Shutdown(req); err != nil {
		fmt.Fprintf(u.Out, "%%%s\n", err)

		return nil
	}

	u.message("SYSMAN", "SHUTDOWN", u.Node)

	return nil
}

// mayShutDown reports whether the process has the privileges SHUTDOWN
// NODE needs: SETPRV, or all of shutdownPrivileges. They are the
// process's current privileges, or SET PROFILE/PRIVILEGES's.
func (u *Utility) mayShutDown() bool {
	current := u.Credentials.Privileges
	if u.havePrivileges {
		current = u.profilePrivileges
	}

	has := func(name string) bool {
		return current&(uint64(1)<<vmsdef.Symbols["PRV$V_"+name]) != 0
	}

	if has("SETPRV") {
		return true
	}

	for _, name := range shutdownPrivileges {
		if !has(name) {
			return false
		}
	}

	return true
}

// minimumMinutes is SHUTDOWN$MINIMUM_MINUTES's number, from the system
// table, and whether it has one: a name whose value isn't a decimal
// number sets no minimum (unconfirmed).
func (u *Utility) minimumMinutes() (int, bool) {
	if u.Logicals == nil {
		return 0, false
	}

	e, err := u.Logicals.Translate(lnm.SystemTableName, minimumMinutesName, lnm.User, lnm.AttrCaseBlind)
	if err != nil || len(e.Equivalences) == 0 {
		return 0, false
	}

	n, err := strconv.Atoi(strings.TrimSpace(e.Equivalences[0].Value))
	if err != nil || n < 0 {
		return 0, false
	}

	return n, true
}
