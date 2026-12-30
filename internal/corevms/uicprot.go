package corevms

import (
	"fmt"
	"slices"

	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/security"
)

// UIC-based protection (docs/planning/PHASE-46 - interprocess comm.md, subtask
// 3): the check VMS makes before letting a process use an object that has an
// owner and a protection mask, such as a mailbox, a global section, or a common
// event flag cluster.
//
// The rule itself is internal/security's (Phase 93), the one rule every
// protected object uses, files included: its package comment explains the
// protection mask's four categories, the privileges BYPASS, SYSPRV,
// GRPPRV, and READALL, and objects owned by [0,0]. These objects have no
// access control lists in govax, so only the owner and the mask count.

// The access kinds, as bits within a category's field: $ARMDEF's. For a
// device (a mailbox), bit 2 is physical I/O and bit 3 logical I/O.
var (
	accessRead     = uint32(security.Read)
	accessWrite    = uint32(security.Write)
	accessPhysical = uint32(security.Physical)
	accessLogical  = uint32(security.Logical)
)

// Credentials are what process p brings to an access check: its UIC, its
// current privileges, the rights identifiers it holds, and MAXSYSGROUP.
// Nothing keeps a copy: each check asks again, so a privilege turned off
// counts at once.
func (p *Process) Credentials() security.Credentials {
	return security.Credentials{
		UIC:         security.UIC(p.UIC),
		Privileges:  p.CurrentPrivileges,
		Rights:      slices.Clone(p.Rights),
		MaxSysGroup: p.MaxSysGroup,

		DefaultProtection: security.Protection(p.DefaultProtection),
	}
}

// Credentials are the credentials of env's process, for RMS and the DCL
// utilities (rms.Context.Credentials, rms.Session.Credentials). While SET
// DEBUG PROTECTION is on they trace each check made with them to the
// debug output, a "DEBUG(PROTECTION):" line each (security.Check).
func (env *Environment) Credentials() security.Credentials {
	creds := env.Process.Credentials()

	if env.System != nil && env.cpu != nil && env.cpu.DebugEnabled(registers.DebugProtection) {
		w := env.cpu.DebugWriter()
		creds.Trace = func(line string) { fmt.Fprintf(w, "DEBUG(PROTECTION): %s\n", line) }
	}

	return creds
}

// OwnCredentials are Credentials without the privileges that only the
// running image gave the process: an image installed with privileges
// runs with its own privileges added to the process's (StartImage), and
// these are the process's credentials as they are without that image.
//
// They are for a file that the system opens on the image's behalf but
// that the user chose, so that an installed image's privileges never
// open a file that the user could not open: the file of a message
// pointer (imagemessages.go).
func (env *Environment) OwnCredentials() security.Credentials {
	creds := env.Credentials()

	p := env.Process
	creds.Privileges &^= p.ImagePrivileges &^ p.ProcessPrivileges

	return creds
}

// uicAccess reports whether env's process may have every access in want
// (accessRead, accessWrite, ...) to the object called name, owned by
// owner (a UIC) with protection mask mask.
func (env *Environment) uicAccess(name string, owner uint32, mask uint16, want uint32) bool {
	return env.uicDecision(name, owner, mask, want).Granted
}

// uicDecision is uicAccess's whole decision: whether it's granted, and
// what the process has and what gave it.
func (env *Environment) uicDecision(name string, owner uint32, mask uint16, want uint32) security.Decision {
	profile := security.Profile{Owner: security.UIC(owner), Protection: security.Protection(mask), Name: name}

	return security.Check(env.Credentials(), profile, security.Access(want))
}
