package corevms

import (
	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/security"
)

// A device's profile asked (docs/planning/PHASE-192 - device security.md,
// Decisions 5, 6, and 9). Every check of a device's access goes through
// deviceAccess, so that the alarm the check should raise (devalarm.go)
// can't be missed by a path that checks on its own
// (TestNoUncheckedDeviceAccess lists the checks).

// deviceEvent is what asked for access to a device, which the alarm a
// check raises names ("channel assignment request ($ASSIGN)").
type deviceEvent int

const (
	eventAssign      deviceEvent = iota // $ASSIGN, and RMS's or DCL's open of a device
	eventAlloc                          // $ALLOC and DCL's ALLOCATE
	eventQIO                            // a $QIO's read or write
	eventGetSecurity                    // $GET_SECURITY, SHOW SECURITY
	eventSetSecurity                    // $SET_SECURITY, SET SECURITY
	eventUse                            // MOUNT, INITIALIZE
)

// deviceAccess reports whether the process has any of wants to the
// device called name, whose profile is p, under the usual rules (the
// system group's, the owner's, the ACL's, SYSPRV's, BYPASS's, GRPPRV's,
// READALL's), and raises the alarm the check calls for (devalarm.go),
// event saying what asked.
func (env *Environment) deviceAccess(name string, p security.Profile, event deviceEvent, wants ...security.Access) bool {
	check := checkDevice(env.Credentials(), p, wants...)
	env.raiseAccessAlarm(deviceObjectName(env, name), p, event, check)

	return check.granted
}

// deviceObjectName is the device called name as an alarm's "Object
// name:" gives it, its full name: _SIMVAX$TTA1:.
func deviceObjectName(env *Environment, name string) string {
	if d, found := env.Devices.Find(name); found {
		return nodeDeviceName(env, d)
	}

	return "_" + env.NodeName + "$" + name + ":"
}

// mayUseDevice reports whether the process has read, write, or control
// access to d, as $ASSIGN of a device that isn't shareable and $ALLOC of
// any device ask (the Guide to System Security's 4.8.3.1; VSI's $ALLOC).
func (env *Environment) mayUseDevice(d *iodev.Device, event deviceEvent) bool {
	o := deviceObject{env: env, name: d.Name}

	return env.deviceAccess(d.Name, o.Profile(), event, security.Read, security.Write, security.Control)
}

// ownedByAnother reports whether d is held by a process other than env's
// (and outside its process tree): allocated to one, held by a started
// queue's symbiont, or, for a device that isn't shareable, owned by the
// process at it (a terminal's logged-in user) or with a channel to it.
// VMS 7.1 refused TESTER OPA0:, SYSTEM's terminal, with SS$_DEVALLOC
// whatever its profile (testdata/dev192's B01, B05).
func (env *Environment) ownedByAnother(d *iodev.Device) bool {
	if d.Allocated() {
		return !env.InTreeOf(d.PID)
	}

	return d.DevChar&devShareable == 0 && d.PID != 0 && !env.InTreeOf(d.PID)
}

// othersChannels reports whether a process other than env's has a
// channel to d: d's reference count is more than env's own channels to
// it. A reference count that isn't zero prevents allocation (the
// Internals book, 18.2.1). *Unconfirmed:* whether the caller's own
// channels do too; govax lets a process allocate a device it has a
// channel to, as it always has. The null device always counts as in use,
// as VMS 7.1's NLA0: was (testdata/dev192's B01: SS$_DEVALLOC).
func (env *Environment) othersChannels(d *iodev.Device) bool {
	if d.Name == nullDeviceName {
		return true
	}

	own := uint32(0)

	for _, c := range env.channels {
		if c.Device == d {
			own++
		}
	}

	return d.RefCnt > own
}
