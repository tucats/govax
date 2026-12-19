package rms

import (
	"errors"
	"testing"

	"github.com/tucats/govax/internal/security"
	"github.com/tucats/ods2/ondisk"
)

// TestSetVolume: SetVolume writes the volume's home block and the mount
// sees the change at once, but for the label, which the mount keeps and
// the next mount reads; a mount's /OWNER_UIC override is never written.
func TestSetVolume(t *testing.T) {
	t.Parallel()

	path := newTestVolumeFile(t, "OLDLABEL")
	mt := NewMountTable()

	if err := mt.Mount("DUA0:", path, true); err != nil {
		t.Fatalf("Mount: %v", err)
	}

	// The mount's override: owner [300,3] for this mount only.
	mt.SetVolumeHome("DUA0:", security.NewUIC(0o300, 3), true, 0, false)

	err := mt.SetVolume("DUA0:", func(h *ondisk.HomeBlock) {
		h.VolumeName = "NEWLABEL"
		h.DefaultExtendSize = 40
	})
	if err != nil {
		t.Fatalf("SetVolume: %v", err)
	}

	if label, _ := mt.VolumeLabel("DUA0:"); label != "OLDLABEL" {
		t.Errorf("the mount's label = %q, want OLDLABEL", label)
	}

	home, _ := mt.Home("DUA0:")
	if home.Extend != 40 {
		t.Errorf("the mount's extend = %d, want 40", home.Extend)
	}

	if home.Owner != security.NewUIC(0o300, 3) {
		t.Errorf("the mount's owner = %v, want its override [300,3]", home.Owner)
	}

	onDisk, err := mt.VolumeHomeBlock("DUA0:")
	if err != nil {
		t.Fatalf("VolumeHomeBlock: %v", err)
	}

	if onDisk.VolumeName != "NEWLABEL" || onDisk.DefaultExtendSize != 40 {
		t.Errorf("the volume's home block: label %q, extend %d", onDisk.VolumeName, onDisk.DefaultExtendSize)
	}

	if onDisk.VolumeOwner == diskUIC(security.NewUIC(0o300, 3)) {
		t.Error("the mount's owner override was written to the volume")
	}

	if err := mt.Dismount("DUA0:"); err != nil {
		t.Fatalf("Dismount: %v", err)
	}

	if err := mt.Mount("DUA0:", path, true); err != nil {
		t.Fatalf("Mount again: %v", err)
	}

	if label, _ := mt.VolumeLabel("DUA0:"); label != "NEWLABEL" {
		t.Errorf("the next mount's label = %q, want NEWLABEL", label)
	}
}

// TestSetVolumeRefusals: a device with nothing mounted, and a volume
// mounted /NOWRITE, are refused, nothing written.
func TestSetVolumeRefusals(t *testing.T) {
	t.Parallel()

	mt := NewMountTable()

	var notMounted *NotMountedError
	if err := mt.SetVolume("DUA1:", func(*ondisk.HomeBlock) {}); !errors.As(err, &notMounted) {
		t.Errorf("SetVolume on an empty device = %v, want *NotMountedError", err)
	}

	if err := mt.Mount("DUA0:", newTestVolumeFile(t, "RO"), false); err != nil {
		t.Fatalf("Mount: %v", err)
	}

	var locked *VolumeWriteLockedError
	if err := mt.SetVolume("DUA0:", func(h *ondisk.HomeBlock) { h.WindowSize = 1 }); !errors.As(err, &locked) {
		t.Errorf("SetVolume on a /NOWRITE volume = %v, want *VolumeWriteLockedError", err)
	}

	if err := mt.SetVolumeProfile("DUA0:", func(p *ondisk.VolumeProfile) { p.SetProtection(0xF000) }); !errors.As(err, &locked) {
		t.Errorf("SetVolumeProfile on a /NOWRITE volume = %v, want *VolumeWriteLockedError", err)
	}
}

// TestVolumeProfileAtMount: the profile is read from SECURITY.SYS at the
// mount, and SetVolumeProfile's change is kept and read by the next
// mount.
func TestVolumeProfileAtMount(t *testing.T) {
	t.Parallel()

	path := newTestVolumeFile(t, "PROF")
	mt := NewMountTable()

	if err := mt.Mount("DUA0:", path, true); err != nil {
		t.Fatalf("Mount: %v", err)
	}

	p, ok, err := mt.VolumeSecurity("DUA0:")
	if err != nil || !ok {
		t.Fatalf("VolumeSecurity = %v, %v", ok, err)
	}

	if label, _ := p.Label(); label != "PROF" {
		t.Errorf("profile's label = %q", label)
	}

	if err := mt.SetVolumeProfile("DUA0:", func(p *ondisk.VolumeProfile) { p.SetProtection(0xFF00) }); err != nil {
		t.Fatalf("SetVolumeProfile: %v", err)
	}

	if p, _, _ := mt.VolumeSecurity("DUA0:"); func() uint16 { v, _ := p.Protection(); return v }() != 0xFF00 {
		t.Error("the mount's profile didn't keep the change")
	}

	if err := mt.Dismount("DUA0:"); err != nil {
		t.Fatalf("Dismount: %v", err)
	}

	if err := mt.Mount("DUA0:", path, true); err != nil {
		t.Fatalf("Mount again: %v", err)
	}

	p, _, _ = mt.VolumeSecurity("DUA0:")
	if prot, _ := p.Protection(); prot != 0xFF00 {
		t.Errorf("the next mount's profile protection = %#04x, want 0xFF00", prot)
	}
}

// TestMayControlVolume holds MayControlVolume to the Guide to System
// Security's rule: the owner and system users, and VOLPRO, but over a
// volume mounted /SYSTEM only with SYSNAM.
func TestMayControlVolume(t *testing.T) {
	t.Parallel()

	mt := NewMountTable()

	if err := mt.MountAs("DUA0:", newTestVolumeFile(t, "SYS"), true, Ownership{Kind: MountSystem}); err != nil {
		t.Fatalf("MountAs system: %v", err)
	}

	if err := mt.MountAs("DUA1:", newTestVolumeFile(t, "GRP"), true, Ownership{Kind: MountGroup, Group: 0o200}); err != nil {
		t.Fatalf("MountAs group: %v", err)
	}

	// Both volumes are owned by [200,201] for these cases.
	for _, d := range []string{"DUA0:", "DUA1:"} {
		mt.SetVolumeHome(d, security.NewUIC(0o200, 0o201), true, 0, false)
	}

	user := func(group, member uint32, privs ...uint64) security.Credentials {
		c := security.Credentials{UIC: security.NewUIC(group, member)}
		for _, p := range privs {
			c.Privileges |= p
		}

		return c
	}

	cases := []struct {
		name   string
		creds  security.Credentials
		device string
		want   bool
	}{
		{"owner", user(0o200, 0o201), "DUA0:", true},
		{"group member", user(0o200, 0o202), "DUA1:", false},
		{"stranger", user(0o300, 1), "DUA1:", false},
		{"system user", user(1, 4), "DUA1:", true},
		{"SYSPRV", user(0o300, 1, security.PrivSYSPRV), "DUA1:", true},
		{"VOLPRO, group volume", user(0o300, 1, security.PrivVOLPRO), "DUA1:", true},
		{"VOLPRO, system volume", user(0o300, 1, security.PrivVOLPRO), "DUA0:", false},
		{"VOLPRO and SYSNAM, system volume", user(0o300, 1, security.PrivVOLPRO, security.PrivSYSNAM), "DUA0:", true},
	}

	for _, tc := range cases {
		got, err := mt.MayControlVolume(tc.creds, tc.device)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}

		if got != tc.want {
			t.Errorf("%s: MayControlVolume = %v, want %v", tc.name, got, tc.want)
		}
	}
}
