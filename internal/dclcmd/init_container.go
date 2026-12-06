package dclcmd

import (
	"os"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmserrors"
)

// This file implements the console INITIALIZE/CONTAINER command
// (docs/planning/PHASE-23.md, subtask 4) — the operator-facing half of "format a
// brand-new, empty ODS-2 volume". The actual work (writing the on-disk
// volume structures) already lives in the sibling internal/rms package's
// InitializeContainer (initialize.go, this same subtask); this file is a
// thin, console-specific layer on top of it, mirroring mount.go's own
// Mount/Dismount wrappers around internal/rms.MountTable and default.go's
// SetDefault/ShowDefault wrappers around internal/rms.Session.
//
// # A note for a reader new to Go
//
// The method below has the receiver "(c *Context)", meaning it's called as
// c.InitializeContainer(...) on a *Context value. It doesn't need to read
// or write any of Context's own fields (c.Mounts, c.ContainerSession, ...)
// — unlike Mount, INITIALIZE/CONTAINER doesn't touch the mount table or
// the operator's current default directory at all, it just builds a new,
// unattached container file — but it's still defined as a method (rather
// than a free function) to match every other console command's calling
// convention (d.Console.cmd().InitializeContainer(...) from
// internal/console/dispatch.go, the same shape as
// d.Console.cmd().Mount(...)).

// InitializeContainer formats path as a brand-new, empty ODS-2 volume: a
// zero-filled host file of blocks 512-byte blocks, with just enough
// on-disk structure (an index file, a master file directory, a free-space
// bitmap, ...) to make it a valid volume — see the sibling
// internal/rms.InitializeContainer's own doc comment for the full
// behavioral explanation. Matching real VMS's own INITIALIZE, and ods2's
// own cmdInitialize (this command's direct behavioral reference), the
// volume is not mounted afterward — a following MOUNT command attaches it
// to a device name like any other container.
//
// Any failure (a size of zero blocks, a container path that can't be
// created, a volume too small for the minimal reserved-file layout, a
// label too long for its fixed on-disk width, ...) is reported as the
// CLI_INITFAIL console status rather than a bare Go error, per
// docs/planning/PHASE-23.md's "Status-code / error translation" design section.
// (Phase 23 used SS_BADPARAM with an INITIALIZE-specific message; Phase 25
// gave SS$_BADPARAM back its real text and this command its own code.)
func (c *Context) InitializeContainer(path string, blocks uint32, label string, clusterSize uint16, devType string) error {
	if err := rms.InitializeContainer(path, blocks, label, clusterSize, devType); err != nil {
		return vmserrors.Wrap(vmserrors.CLI_INITFAIL, err, path)
	}

	return nil
}

// InitializeContainerCommand is the console's INITIALIZE/CONTAINER:
// InitializeContainer, but a container that already exists, whose volume
// it writes over, needs VOLPRO, as INITIALIZE of another's volume does
// on VMS (docs/planning/PHASE-94 - privileges.md, Decision 10; the
// message, %SYSTEM-F-NOPRIV, is govax's choice). Making a new one needs
// nothing. The container is a host file, so with vax.host.sysprv on
// either needs SYSPRV first (hostCommandPrivilege; docs/planning/PHASE-97
// - host file access.md, Decision 2).
//
// space is /HEADERS and /DIRECTORIES: what the index file and the MFD are
// made with, zero for INITIALIZE's defaults.
func (c *Context) InitializeContainerCommand(path string, blocks uint32, label string, clusterSize uint16, devType string,
	space rms.ContainerSpace,
) error {
	// A long command gives the machine up now and then (context.go).
	defer c.yielding()()

	if err := c.hostCommandPrivilege(); err != nil {
		return err
	}

	if _, err := os.Stat(path); err == nil {
		if err := c.commandPrivilege("INITIALIZE/CONTAINER"); err != nil {
			return err
		}
	}

	if err := rms.InitializeContainerWith(path, blocks, label, clusterSize, devType, space); err != nil {
		return vmserrors.Wrap(vmserrors.CLI_INITFAIL, err, path)
	}

	return nil
}
