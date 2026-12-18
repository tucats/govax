package dclcmd

import (
	"regexp"
	"strings"

	"github.com/tucats/govax/internal/lnm"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// This file is DCL's ALLOCATE and DEALLOCATE (docs/planning/PHASE-148 -
// volumes among users.md, Decision 8): a process reserving a device for
// itself, and giving it back.
//
// # Allocation, for a reader new to VMS
//
// Allocating a device makes it one process's: no other process may
// assign a channel to it ($ASSIGN says SS$_DEVALLOC), or mount it, until
// the process deallocates it or is deleted. The system services $ALLOC
// and $DALLOC do it (internal/corevms's devices.go); ALLOCATE and
// DEALLOCATE call their work from supervisor mode, DCL's, so that the
// allocation outlasts the image running when it was made, as VMS's
// commands do. A plain MOUNT allocates a private volume's device itself
// (mountkind.go).

// ssNoDevAvl is the status ALLOCATE reports when no device of a name
// without a unit is free.
var ssNoDevAvl = vmsdef.Symbols["SS$_NODEVAVL"]

// AllocateRequest is an ALLOCATE command.
type AllocateRequest struct {
	// Devices are the device names to try, in order: the first that can
	// be allocated is. Each may be a logical name, or a name with no
	// unit number ("DUA", "MD"), which is any device whose name begins
	// with it; with Generic, each is a device type (RD53).
	Devices []string

	// LogicalName, if not empty, is defined in the process table as the
	// device's physical name.
	LogicalName string

	// Generic is /GENERIC, and Log is /LOG (the default), which reports
	// the device allocated and a logical name superseded.
	Generic, Log bool
}

// unitless matches a device name with no unit number, which ALLOCATE
// takes as any device whose name begins with it.
var unitless = regexp.MustCompile(`^_?[A-Z]{1,4}$`)

// Allocate is ALLOCATE: the first device of req.Devices that can be
// allocated is allocated to the process, and %DCL-I-ALLOC names it:
//
//	%DCL-I-ALLOC, _NODE$DUA1: allocated
//
// The device's full name, as VMS 7.1's was (testdata/vol148's A03), is
// also the logical name's value.
// A device the process has allocated already is reported the same way.
// $STATUS is DCL's CLI$_NORMAL, or SS$_NORMAL when a logical name was
// defined that wasn't there (DefineLogicalName's), as VMS 7.1 left it
// (testdata/vol148's A03, A04, A08, T11). When none can be, the
// last device's refusal is the command's: %SYSTEM-W-DEVALLOC for one
// another process has, %SYSTEM-F-DEVMOUNT for one with a volume
// mounted, %SYSTEM-W-NOSUCHDEV, or %SYSTEM-W-NODEVAVL when no device of
// a name without a unit is free.
//
// The logical name is defined in the process table, in supervisor
// mode, as ASSIGN would, with %DCL-I-SUPERSEDE when it replaces one.
func (c *Context) Allocate(req AllocateRequest) error {
	if c.RTL == nil {
		return vmserrors.New(vmserrors.SS_NOSUCHDEV)
	}

	physical, status := "", uint32(vmserrors.SS_NOSUCHDEV)

	for _, name := range req.Devices {
		name = strings.ToUpper(strings.TrimSuffix(strings.TrimSpace(name), ":"))

		if !req.Generic && unitless.MatchString(name) && !c.isLogicalName(name) {
			candidates := c.RTL.AllocatableDevices(name)
			if len(candidates) == 0 {
				status = ssNoDevAvl

				continue
			}

			name = "_" + candidates[0]
		}

		if physical, status = c.RTL.AllocateDevice(name, req.Generic); physical != "" {
			break
		}
	}

	if physical == "" {
		return statusFailure(status)
	}

	if req.Log {
		c.Printf("%%DCL-I-ALLOC, %s allocated\n", physical)
	}

	if name := strings.TrimSuffix(strings.TrimSpace(req.LogicalName), ":"); name != "" {
		if err := c.DefineLogicalName(lnm.ProcessTableName, strings.ToUpper(name), []string{physical},
			lnm.Supervisor, 0, req.Log); err != nil {
			return err
		}
	}

	return nil
}

// isLogicalName reports whether name translates to something other than
// itself, so that ALLOCATE takes it as the device it names.
func (c *Context) isLogicalName(name string) bool {
	physical, err := rms.PhysicalDevice(c.Logicals, name)

	return err == nil && physical != strings.TrimPrefix(name, "_")
}

// DeallocateRequest is a DEALLOCATE command: Device, or with All every
// device the process allocated.
type DeallocateRequest struct {
	Device string
	All    bool
}

// Deallocate is DEALLOCATE: the device (a logical name is translated) is
// deallocated, and no message is shown. A device the process hasn't
// allocated is %SYSTEM-W-DEVNOTALLOC; one with a channel assigned,
// %SYSTEM-W-DEVASSIGN; one with a volume mounted, %SYSTEM-F-DEVMOUNT
// (unconfirmed). /ALL deallocates every device the process allocated
// from DCL or an image's user mode that isn't in use, silently. The
// logical name ALLOCATE defined stays: DEASSIGN deletes it.
func (c *Context) Deallocate(req DeallocateRequest) error {
	if c.RTL == nil {
		return nil
	}

	device := strings.TrimSpace(req.Device)

	switch {
	case req.All && device != "":
		// VMS 7.1's DEALLOCATE/ALL takes no parameter (testdata/vol148's
		// A17).
		return vmserrors.NewSegment(vmserrors.CLI_MAXPARM, strings.ToUpper(strings.TrimSuffix(device, ":")))
	case req.All:
		c.RTL.DeallocateAllDevices()

		return c.normalStatus(nil)
	case device == "":
		return vmserrors.New(vmserrors.CLI_INSFPRM)
	}

	if st := c.RTL.DeallocateDevice(strings.TrimSuffix(device, ":")); st&1 == 0 {
		return statusFailure(st)
	}

	return c.normalStatus(nil)
}

// statusFailure is a system service's failure status as a command's
// error: its message from VMS's message tables.
func statusFailure(status uint32) error {
	return vmserrors.ConditionError{Status: status, Text: strings.TrimPrefix(ConditionLine(status), "-")}
}
