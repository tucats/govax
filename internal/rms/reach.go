package rms

import "github.com/tucats/ods2/volume"

// Who reaches a mounted volume (docs/planning/PHASE-148 - volumes among
// users.md, Decision 4).
//
// A private volume is its owner's (and its owner's subprocesses', and a
// process's with SHARE privilege); every other kind is every process's,
// as VMS 7.1 had it (the phase doc's A.9). internal/corevms decides
// (Environment.VolumeReach) and gives each process's Session the rule as
// a function, VolumeReach, as it gives it HostAccess. This package asks
// it in one place: every lookup of a volume for a process goes through
// lookupVolume, Session's or Context's, and a volume the process may not
// reach is not found, as if nothing were mounted there. Then the
// refusal's status tells the caller why (NotMountedError.Refused, and a
// Context's unreachable). TestNoUncheckedVolumes holds the package to
// it: a MountTable lookup anywhere else must be named there, with its
// reason.

// ssDevAlloc is the status VolumeReach refuses with, and ssDevNotMount
// the refusal of a new open of a file on a volume marked for dismount
// (marked.go).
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

// lookupTape is the session's one way to look up the tape mounted on
// device: MountTable.TapeMounted, except that a tape the session's
// process may not reach (another job's private mount) isn't found, as
// lookupVolume doesn't find such a disk (docs/SECURITY.md, S3-1).
func (s *Session) lookupTape(device string) (TapeMount, bool) {
	m, ok := s.Mounts.TapeMounted(device)
	if !ok || s.reach(device) != 0 {
		return TapeMount{}, false
	}

	return m, true
}

// reachTape is nil if the session's process may reach the tape on
// device, else the refusal, a *NotMountedError: the check for a
// Session method that a caller hands a tape's device directly.
func (s *Session) reachTape(device string) error {
	if s.reach(device) != 0 {
		return s.notMounted(device)
	}

	return nil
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
		// No disk, but another job's private tape may be mounted there,
		// which the process doesn't reach either (lookupTape).
		ctx.unreachable = ctx.Session.reach(device)

		return nil, false
	}

	if st := ctx.Session.reach(device); st != 0 {
		ctx.unreachable = st

		return nil, false
	}

	return vol, true
}

// refusedStatus is the RMS status for a device lookupVolume didn't find:
// RMS$_DNR for another job's private volume, which VMS 7.1's $OPEN and
// $SEARCH gave (testdata/vol148's J01, J04, J05), and for a volume
// marked for dismount (lookupVolumeToOpen); otherwise fallback, the
// caller's own status for a device with nothing mounted.
func (ctx *Context) refusedStatus(fallback uint32) uint32 {
	if ctx.unreachable == ssDevAlloc || ctx.unreachable == ssDevNotMount {
		return rmsDeviceNotReady
	}

	return fallback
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
