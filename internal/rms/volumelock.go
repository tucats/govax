package rms

import (
	"errors"

	"github.com/tucats/govax/internal/security"
)

// This file is a volume's allocation lock (docs/planning/PHASE-164 - disk
// quotas.md, Decision 7): IO$_ACPCONTROL's FIB$C_LOCK_VOL and
// FIB$C_UNLK_VOL. A program that sets an owner's usage in the quota file
// (FIB$V_MOD_USE) locks the volume first, so that no file grows or is
// made while it counts what each owner has, and unlocks it after.
//
// govax's lock is a state of the mount. While it is set the volume's
// keeper (quota.go) refuses every create and extend that a process asks
// for, with ErrAllocationLocked; what can't be refused (an extension
// header, a directory's growth, the quota file's own growth) and govax's
// own work still go through. The lock is the locker's: the disk driver
// keeps it on the channel that set it, and lets it go when that channel
// is deassigned, as well as at UNLK_VOL. DISMOUNT drops it with the mount.

// ErrAllocationLocked is an allocation on a volume locked against it, or
// a LOCK_VOL of a volume another has locked (reported as SS$_WRITLCK:
// govax's choice, unconfirmed).
var ErrAllocationLocked = errors.New("rms: volume is locked against allocation")

// LockVolume locks the volume mounted on device against allocation, for
// the process with credentials creds, which needs SYSPRV, a system UIC,
// or the volume's ownership, as enabling its quotas does (ErrNoPrivilege;
// unconfirmed). A volume locked already is ErrAllocationLocked: the
// caller, which knows who holds the lock, decides whether that is its
// own. A read-only mount is ErrACPWriteLocked.
func (t *MountTable) LockVolume(creds security.Credentials, device string) error {
	if err := t.mayManage(creds, device); err != nil {
		return err
	}

	entry, _ := t.quotaEntry(device)
	if !entry.Writable {
		return ErrACPWriteLocked
	}

	if entry.allocLocked {
		return ErrAllocationLocked
	}

	entry.allocLocked = true
	entry.installKeeper()

	return nil
}

// UnlockVolume lets go of the allocation lock on the volume mounted on
// device; a volume not locked, or no longer mounted, is left as it is.
func (t *MountTable) UnlockVolume(device string) {
	entry, err := t.quotaEntry(device)
	if err != nil || !entry.allocLocked {
		return
	}

	entry.allocLocked = false
	entry.installKeeper()
}

// VolumeLocked reports whether the volume mounted on device is locked
// against allocation.
func (t *MountTable) VolumeLocked(device string) bool {
	entry, err := t.quotaEntry(device)

	return err == nil && entry.allocLocked
}
