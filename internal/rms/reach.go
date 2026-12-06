package rms

import "github.com/tucats/ods2/volume"

// Who reaches a mounted volume (docs/planning/PHASE-148 - volumes among
// users.md, Decision 4).
//
// A volume mounted /SYSTEM is every process's, but one mounted /GROUP is
// only its UIC group's, one mounted /SHARE only the jobs' that mounted
// it, and a private volume only its owner's. internal/corevms decides
// (Environment.VolumeReach) and gives each process's Session the rule as
// a function, VolumeReach, as it gives it HostAccess. This package asks
// it in one place: every lookup of a volume for a process goes through
// lookupVolume, Session's or Context's, and a volume the process may not
// reach is not found, as if nothing were mounted there. Then the
// refusal's status tells the caller why (NotMountedError.Refused, and a
// Context's unreachable). TestNoUncheckedVolumes holds the package to
// it: a MountTable lookup anywhere else must be named there, with its
// reason.

// The statuses VolumeReach refuses with.
var (
	ssDevAlloc    = vmsConst("SS$_DEVALLOC")
	ssDevNotMount = vmsConst("SS$_DEVNOTMOUNT")
)

// reach is VolumeReach's answer for device: 0 if the session's process
// may reach the volume mounted there (or nothing is), else the status
// that refuses it. A nil Session, or one with no VolumeReach, reaches
// everything.
func (s *Session) reach(device string) uint32 {
	if s == nil || s.VolumeReach == nil {
		return 0
	}

	return s.VolumeReach(normalizeDeviceName(device))
}

// lookupVolume is the session's one way to look up the volume mounted on
// device: MountTable.Lookup, except that a volume the session's process
// may not reach isn't found.
func (s *Session) lookupVolume(device string) (*volume.Volume, bool) {
	vol, ok := s.Mounts.Lookup(device)
	if !ok || s.reach(device) != 0 {
		return nil, false
	}

	return vol, true
}

// notMounted is the error for a device lookupVolume didn't find: a
// *NotMountedError, with the refusal's status if a volume is mounted
// there that the process may not reach.
func (s *Session) notMounted(device string) *NotMountedError {
	return &NotMountedError{Device: device, Refused: s.reach(device)}
}

// lookupVolume is the Session's lookupVolume for an RMS service: a volume
// the process may not reach isn't found, and the refusal's status is kept
// in ctx.unreachable for the service's status (refusedStatus) and STV
// (failureSTV, refusedSTV), until the next lookup.
func (ctx *Context) lookupVolume(device string) (*volume.Volume, bool) {
	ctx.unreachable = 0

	vol, ok := ctx.Mounts.Lookup(device)
	if !ok {
		return nil, false
	}

	if st := ctx.Session.reach(device); st != 0 {
		ctx.unreachable = st

		return nil, false
	}

	return vol, true
}

// refusedStatus is the RMS status for a device lookupVolume didn't find:
// for a volume the process may not reach, RMS$_DEV for another job's
// private volume (whose device is allocated) and RMS$_DNR for a group or
// shared volume not mounted for it (both unconfirmed); otherwise
// fallback, the caller's own status for a device with nothing mounted.
func (ctx *Context) refusedStatus(fallback uint32) uint32 {
	switch ctx.unreachable {
	case ssDevAlloc:
		return rmsDeviceError
	case ssDevNotMount:
		return rmsDeviceNotReady
	default:
		return fallback
	}
}

// refusedSTV is the STV for a device lookupVolume didn't find: the
// refusal's status for a volume the process may not reach, otherwise
// fallback.
func (ctx *Context) refusedSTV(fallback uint32) uint32 {
	if ctx.unreachable != 0 {
		return ctx.unreachable
	}

	return fallback
}
