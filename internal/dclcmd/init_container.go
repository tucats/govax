package dclcmd

import (
	"errors"
	"fmt"
	"os"

	"github.com/tucats/govax/internal/hostlock"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmserrors"
)

// This file implements the console INITIALIZE/CONTAINER command
// (docs/planning/PHASE-23 - Files-11 console cmds.md, subtask 4) — the
// operator-facing half of "format a brand-new, empty ODS-2 volume". The actual
// work (writing the on-disk volume structures) already lives in the sibling
// internal/rms package's InitializeContainer (initialize.go, this same
// subtask); this file is a thin, console-specific layer on top of it, mirroring
// mount.go's own Mount/Dismount wrappers around internal/rms.MountTable and
// default.go's SetDefault/ShowDefault wrappers around internal/rms.Session.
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
// A failure is reported by initFailure.
func (c *Context) InitializeContainer(path string, blocks uint32, label string, clusterSize uint16, devType string) error {
	return c.initializeContainer(path, blocks, label, clusterSize, devType, rms.ContainerSpace{})
}

// initializeContainer is InitializeContainer with space, the one way to
// rms's from the commands.
func (c *Context) initializeContainer(path string, blocks uint32, label string, clusterSize uint16, devType string,
	space rms.ContainerSpace,
) error {
	// Asked before the lock is tried, for a file system without locks.
	if c.Mounts != nil {
		if _, ok := c.Mounts.AttachedTo(path); ok {
			return c.containerInUse(path)
		}
	}

	if err := rms.InitializeContainerWith(path, blocks, label, clusterSize, devType, space); err != nil {
		return c.initFailure(err, path)
	}

	return nil
}

// initFailure is INITIALIZE's message for err, its failure to make the
// container file path:
//
//   - a container file the host wouldn't create is INIT's OPENOUT, the
//     path in double quotes, over RMS's condition for the host's error
//     (docs/planning/PHASE-157 - normalized messages.md, D.3 and D.6):
//     %INIT-F-OPENOUT, error opening "X.DSK" as output, -RMS-E-DNF;
//   - one that is in use is containerInUse's;
//   - a qualifier's message (a size INITIALIZE can't use) is itself;
//   - anything else (a volume too small for its reserved files, a label
//     too long for its field) is CLI_INITFAIL, still govax's.
//
// VMS's INITIALIZE makes no host files, so OPENOUT is govax's choice of
// VMS's shared message; INIT's facility number isn't known, so $STATUS is
// RMS's condition (unconfirmed).
func (c *Context) initFailure(err error, path string) error {
	var (
		create *rms.ContainerCreateError
		vmsErr vmserrors.VMSError
	)

	switch {
	case errors.Is(err, hostlock.ErrLocked):
		return c.containerInUse(path)
	case errors.As(err, &create):
		return fileConditionMessage("INIT-F", "OPENOUT", c.hostFileCondition(create.Err, path, true))
	case errors.As(err, &vmsErr):
		return err
	}

	return vmserrors.Wrap(vmserrors.CLI_INITFAIL, rms.ExplainOwn(err, true), path)
}

// containerInUse is INITIALIZE's refusal of the container at path, which
// is locked: INUSE, naming the drive, when this session has it, else BUSY,
// the host told who has it.
func (c *Context) containerInUse(path string) error {
	ident, text := "BUSY", fmt.Sprintf("container %s is in use by another govax session", rms.QuoteHost(path))

	if c.Mounts != nil {
		if device, ok := c.Mounts.AttachedTo(path); ok {
			ident, text = "INUSE", fmt.Sprintf("container %s is attached to %s", rms.QuoteHost(path), c.driveName(device))
		}
	}

	if ident == "BUSY" && c.RTL != nil {
		c.RTL.System.ReportHostLock(path, "the container cannot be initialized")
	}

	return vmserrors.ConditionError{Status: vmserrors.MountContainerCodes[ident] | stsInhibitMsg, Text: "INIT-F-" + ident + ", " + text}
}

// InitializeContainerCommand is the console's INITIALIZE/CONTAINER:
// InitializeContainer, but a container that already exists, whose volume
// it writes over, needs VOLPRO, as INITIALIZE of another's volume does
// on VMS (docs/planning/PHASE-94 - privileges.md, Decision 10; the
// message, %SYSTEM-F-NOPRIV, is govax's choice). Making a new one needs
// nothing. The container is a host file, so with vax.sysprv.host on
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

	path, err := expandHome(path)
	if err != nil {
		return err
	}

	if _, err := os.Stat(path); err == nil {
		if err := c.commandPrivilege("INITIALIZE/CONTAINER"); err != nil {
			return err
		}
	}

	// The volume is dated by the system's time.
	space.Clock = c.systemNow

	return c.initializeContainer(path, blocks, label, clusterSize, devType, space)
}
