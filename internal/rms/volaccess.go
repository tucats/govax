package rms

import (
	"strings"
	"sync"

	"github.com/tucats/govax/internal/security"
	"github.com/tucats/ods2/volume"
)

// Volume protection (docs/planning/PHASE-194 - SET VOLUME.md, Decision
// 7). A volume has a profile of its own, an owner and a protection code
// in its home block and an ACL in SECURITY.SYS, and every access to a
// file or directory on it asks the volume first. A volume's four access
// bits mean, in order:
//
//   - R (read): look names up and read files, as DIRECTORY and TYPE do;
//   - W (write): write files, and change a directory's entries;
//   - C (create): make a new file or directory;
//   - D (delete): delete a file, and rename one (its old name's removal).
//
// VMS 7.1 refused the world each in turn (testdata/vol194's F01 to F05:
// with W:RWC a rename was RMS-F-RMV with SYSTEM-F-NOPRIV, its remove step
// refused), and with every category given R alone refused a create to
// SYSTEM without privileges and with SYSPRV or READALL, and allowed
// everything with BYPASS (F06). That is security.Check's rule for any
// object, BYPASS being the one privilege that overrides a protection
// code entirely; govax's own work is BYPASS (unchecked), so a narrowed
// system volume never stops the system.
//
// Every volume govax makes has protection 0, every access to every
// category, and no ACL, so the check costs nothing until someone narrows
// one (volumeAllows' first test).

// volumeCreate is a volume's C, create access: the protection code's
// third bit, where a file's E (execute) is.
var volumeCreate = security.Execute

// volumeACLs are the ACLs of the volumes mounted, from SECURITY.SYS, by
// volume. The access checks are functions of an ods2 Volume, which has no
// place for them, and the mount table that reads them (readVolumeProfile,
// SetVolumeProfile) isn't at hand where a check is made; so the mount
// table keeps them here, set at each mount and change and taken away at
// the dismount (forgetVolumeACL). A volume with no ACL has no entry.
var volumeACLs = struct {
	sync.RWMutex
	m map[*volume.Volume][]security.ACE
}{m: map[*volume.Volume][]security.ACE{}}

// noteVolumeACL records vol's ACL, raw, as SECURITY.SYS holds it.
func noteVolumeACL(vol *volume.Volume, raw []byte) {
	acl, _ := security.DecodeACL(raw)

	volumeACLs.Lock()
	defer volumeACLs.Unlock()

	if len(acl) == 0 {
		delete(volumeACLs.m, vol)

		return
	}

	volumeACLs.m[vol] = acl
}

// forgetVolumeACL takes vol's ACL away, at its dismount.
func forgetVolumeACL(vol *volume.Volume) {
	volumeACLs.Lock()
	defer volumeACLs.Unlock()

	delete(volumeACLs.m, vol)
}

// volumeACL is vol's ACL, nil for none.
func volumeACL(vol *volume.Volume) []security.ACE {
	volumeACLs.RLock()
	defer volumeACLs.RUnlock()

	return volumeACLs.m[vol]
}

// volumeAccessFor is the volume access an access want to a file or
// directory on it needs: R for a file's R or E (a lookup is either), W
// for its W, D for its D. CONTROL of a file asks nothing of the volume
// (unconfirmed: F06's SET SECURITY of a file came only with BYPASS, after
// the create the job stopped at).
func volumeAccessFor(want security.Access) security.Access {
	var need security.Access

	if want&(security.Read|security.Execute) != 0 {
		need |= security.Read
	}

	if want&security.Write != 0 {
		need |= security.Write
	}

	if want&security.Delete != 0 {
		need |= security.Delete
	}

	return need
}

// volumeAllows reports whether creds give need, a volume's accesses
// (R, W, volumeCreate, D), to vol: its owner and protection as the mount
// sees them (a mount's /OWNER_UIC and /PROTECTION included) and its ACL.
// A volume with protection 0 and no ACL gives everything.
func volumeAllows(creds security.Credentials, vol *volume.Volume, need security.Access) bool {
	if need == 0 || vol == nil || len(vol.Devices) == 0 || vol.Devices[0] == nil {
		return true
	}

	home := vol.Devices[0].Home
	acl := volumeACL(vol)

	if home.Protection == 0 && len(acl) == 0 {
		return true
	}

	p := security.Profile{
		Owner:      uicOf(home.VolumeOwner),
		Protection: security.Protection(home.Protection),
		ACL:        acl,
		Name:       strings.TrimRight(home.VolumeName, " "),
	}

	return security.Check(creds, p, need).Granted
}
