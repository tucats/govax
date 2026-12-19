package rms

import (
	"testing"

	"github.com/tucats/govax/internal/security"
	"github.com/tucats/ods2/ondisk"
)

// volumeProtection gives f's volume protection (a mask, a set bit
// denying), through SET VOLUME's way (SetVolume).
func (f *accessFixture) volumeProtection(protection uint16) {
	f.t.Helper()

	if err := f.s.Mounts.SetVolume("DUA0", func(h *ondisk.HomeBlock) { h.Protection = protection }); err != nil {
		f.t.Fatalf("SetVolume: %v", err)
	}
}

// worldVolume is a volume protection giving the system, owner, and group
// every access and the world what's given: R, W, C (volumeCreate), D.
func worldVolume(a security.Access) uint16 {
	return (uint16(0xF) &^ uint16(a)) << 12
}

// TestVolumeProtection: every access to a file or directory asks the
// volume's protection first, as VMS 7.1's did for TESTER in the world
// category (testdata/vol194's F01 to F05): nothing refuses a lookup, R
// gives reading, W writing, C creating, and D deleting and renaming (the
// remove step's RMS$_RMV).
func TestVolumeProtection(t *testing.T) {
	f := newAccessFixture(t, "VP")
	f.file("DUA0:[VP]KEEP.DAT", uicA, protAll)
	f.file("DUA0:[VP]OLD.DAT", uicA, protAll)

	r, w, c, d := security.Read, security.Write, volumeCreate, security.Delete
	world := account(uicC, 0)

	// The world: nothing.
	f.volumeProtection(worldVolume(0))
	f.as(world)
	sts, stv := f.open("DUA0:[VP]KEEP.DAT", facGet)
	refused(t, "a read, W:", sts, stv)

	// R: reading, not writing or creating.
	f.volumeProtection(worldVolume(r))
	sts, stv = f.open("DUA0:[VP]KEEP.DAT", facGet)
	allowed(t, "a read, W:R", sts, stv)
	sts, stv = f.open("DUA0:[VP]KEEP.DAT", facPut)
	refused(t, "a write, W:R", sts, stv)

	// RW: writing, still no creating (F03).
	f.volumeProtection(worldVolume(r | w))
	sts, stv = f.open("DUA0:[VP]KEEP.DAT", facPut)
	allowed(t, "a write, W:RW", sts, stv)
	sts, stv = f.create("DUA0:[VP]NEW1.DAT", 0)
	refused(t, "a create, W:RW", sts, stv)

	// RWC: creating, but not renaming, whose remove step needs D (F04).
	f.volumeProtection(worldVolume(r | w | c))
	sts, stv = f.create("DUA0:[VP]NEW2.DAT", 0)
	allowed(t, "a create, W:RWC", sts, stv)

	if _, sts, stv := renameText(f.ctx, "DUA0:[VP]OLD.DAT", "DUA0:[VP]OLD2.DAT"); sts != rmsRemoveFailed || stv != ssNoPriv {
		t.Errorf("a rename, W:RWC: %#x, STV %#x; want RMS$_RMV, SS$_NOPRIV", sts, stv)
	}

	sts, stv = f.erase("DUA0:[VP]NEW2.DAT")
	refused(t, "a delete, W:RWC", sts, stv)

	// RWD: deleting and renaming, not creating (F05).
	f.volumeProtection(worldVolume(r | w | d))
	sts, stv = f.create("DUA0:[VP]NEW3.DAT", 0)
	refused(t, "a create, W:RWD", sts, stv)

	if _, sts, _ := renameText(f.ctx, "DUA0:[VP]OLD.DAT", "DUA0:[VP]OLD2.DAT"); sts != rmsNormal {
		t.Errorf("a rename, W:RWD: %#x", sts)
	}

	sts, stv = f.erase("DUA0:[VP]NEW2.DAT")
	allowed(t, "a delete, W:RWD", sts, stv)
}

// TestVolumeProtectionPrivileges: with every category given R alone,
// SYSTEM's UIC without privileges, with SYSPRV, and with READALL reads
// but can't create; BYPASS can (testdata/vol194's F06).
func TestVolumeProtectionPrivileges(t *testing.T) {
	f := newAccessFixture(t, "VQ")
	f.file("DUA0:[VQ]KEEP.DAT", uicA, protAll)
	f.volumeProtection(everyone(security.Read))

	system := security.NewUIC(1, 4)

	for _, c := range []struct {
		name  string
		privs uint64
	}{
		{"none", 0},
		{"SYSPRV", security.PrivSYSPRV},
		{"READALL", security.PrivREADALL},
	} {
		f.as(account(system, c.privs))

		sts, stv := f.open("DUA0:[VQ]KEEP.DAT", facGet)
		allowed(t, c.name+": a read", sts, stv)

		sts, stv = f.create("DUA0:[VQ]NEW.DAT", 0)
		refused(t, c.name+": a create", sts, stv)
	}

	f.as(account(system, security.PrivBYPASS))

	sts, stv := f.create("DUA0:[VQ]NEW.DAT", 0)
	allowed(t, "BYPASS: a create", sts, stv)
}

// TestVolumeACL: the volume's ACL counts in its checks: an ACE giving
// the world's user C lets it create where the code doesn't, from the
// moment SET SECURITY/CLASS=VOLUME writes it and at the next mount; its
// removal takes it away.
func TestVolumeACL(t *testing.T) {
	f := newAccessFixture(t, "VA")
	f.volumeProtection(worldVolume(security.Read | security.Write))
	f.as(account(uicC, 0))

	sts, stv := f.create("DUA0:[VA]NEW1.DAT", 0)
	refused(t, "a create without the ACE", sts, stv)

	// IDENTIFIER=[300,1],ACCESS=READ+WRITE+CREATE.
	ace := []byte{0x0C, 0x01, 0x00, 0x00, 0x07, 0x00, 0x00, 0x00, 0x01, 0x00, 0xC0, 0x00}
	if err := f.s.ChangeVolumeSecurity("DUA0:", VolumeSecurityChange{ACL: ace}); err != nil {
		t.Fatalf("ChangeVolumeSecurity: %v", err)
	}

	sts, stv = f.create("DUA0:[VA]NEW2.DAT", 0)
	allowed(t, "a create with the ACE", sts, stv)

	if err := f.s.ChangeVolumeSecurity("DUA0:", VolumeSecurityChange{ACL: []byte{}}); err != nil {
		t.Fatalf("ChangeVolumeSecurity: %v", err)
	}

	sts, stv = f.create("DUA0:[VA]NEW3.DAT", 0)
	refused(t, "a create after the ACE's removal", sts, stv)

	if len(volumeACL(f.vol)) != 0 {
		t.Error("the ACL is still kept")
	}
}
