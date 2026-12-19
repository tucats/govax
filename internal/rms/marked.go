package rms

import (
	"sort"

	"github.com/tucats/ods2/volume"
)

// A volume marked for dismount (docs/planning/PHASE-193 - mount
// services.md, Decision 9). A dismount that would end a volume with
// files still open on it refuses, unless it overrides the checks
// ($DISMOU's DMT$M_OVR_CHECKS, DISMOUNT/OVERRIDE=CHECKS): then the volume
// is marked for dismount. VMS 7.1 did this (testdata/mnt193's I cases):
//
//   - the volume's mounts are gone (MOUNTCNT 0) and its logical names
//     with them, but it is still mounted (MNT and DMT true, SHOW DEVICE
//     "Mounted dismount");
//   - a new open of a file on it is refused with RMS$_DNR, while a
//     channel may still be assigned to the device and a directory search
//     still lists its files;
//   - when the last file open on it closes, it is dismounted.
//
// The closes happen in many places (RMS's $CLOSE, a process's rundown,
// a command's file), so the last one isn't caught where it happens: the
// system asks DismountMarked before each scheduling choice
// (corevms's pollEvents), which dismounts every marked volume with no
// file open.

// MarkForDismount marks device's volume for dismount: every mount of it
// is taken away, and done is called once it has been dismounted, after
// the last file open on it closes (DismountMarked). noUnload is the
// marking dismount's DMT$M_NOUNLOAD (MarkedNoUnload). It reports whether
// anything is mounted there. The caller deletes the volume's logical
// names, as a dismount does.
func (t *MountTable) MarkForDismount(device string, noUnload bool, done func()) bool {
	entry, ok := t.mounts[normalizeDeviceName(device)]
	if !ok {
		return false
	}

	entry.owner.Jobs = nil
	if entry.owner.Kind == MountSystem || entry.owner.Kind == MountGroup {
		entry.owner.BaseGone = true
	}

	entry.marked, entry.markDone, entry.markNoUnload = true, done, noUnload

	return true
}

// MarkedForDismount reports whether device's volume is marked for
// dismount.
func (t *MountTable) MarkedForDismount(device string) bool {
	entry, ok := t.mounts[normalizeDeviceName(device)]

	return ok && entry.marked
}

// MarkedNoUnload reports whether device's volume is marked for dismount
// by a dismount that asked that it not be unloaded.
func (t *MountTable) MarkedNoUnload(device string) bool {
	entry, ok := t.mounts[normalizeDeviceName(device)]

	return ok && entry.marked && entry.markNoUnload
}

// SetDismountHold gives the table held, which reports whether something
// outside a volume's open files keeps the volume marked for dismount on
// device (a normalized device name) mounted: an image installed from it
// (corevms's known file list).
func (t *MountTable) SetDismountHold(held func(device string) bool) {
	t.dismountHold = held
}

// DismountMarked dismounts every volume marked for dismount that has no
// file open now and nothing holding it (SetDismountHold), in device-name
// order, and calls each one's done. A volume whose dismount fails stays
// marked, to be tried again. RMS's $CLOSE, and the close of a
// process-permanent file (DCL's CLOSE), ask it after their close; the
// system asks it before each scheduling choice, for the rest.
func (t *MountTable) DismountMarked() {
	if t == nil {
		return
	}

	var due []string

	for key, entry := range t.mounts {
		if entry.marked && t.userFilesOpen(entry) == 0 && (t.dismountHold == nil || !t.dismountHold(key)) {
			due = append(due, key)
		}
	}

	if len(due) == 0 {
		return
	}

	sort.Strings(due)

	for _, key := range due {
		done := t.mounts[key].markDone

		if err := t.dismount(key, false); err != nil {
			continue
		}

		if done != nil {
			done()
		}
	}
}

// userFilesOpen is how many files are open on entry's volume, the quota
// file its mount holds open not counted.
func (t *MountTable) userFilesOpen(entry *mountedVolume) int {
	n := entry.Volume.OpenFiles()
	if entry.quotas != nil {
		n--
	}

	return n
}

// lookupVolumeToOpen is lookupVolume for a service that opens or makes a
// file ($OPEN, $CREATE, an open by file ID, DCL's OPEN): a volume marked
// for dismount isn't found, its status RMS$_DNR (refusedStatus) with
// SS$_DEVNOTMOUNT its STV (unconfirmed), as VMS 7.1 refused a new open
// of one (testdata/mnt193's I cases).
func (ctx *Context) lookupVolumeToOpen(device string) (*volume.Volume, bool) {
	vol, ok := ctx.lookupVolume(device)
	if ok && ctx.Mounts.MarkedForDismount(device) {
		ctx.unreachable = ssDevNotMount

		return nil, false
	}

	return vol, ok
}
