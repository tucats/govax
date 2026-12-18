package corevms

import (
	"testing"

	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/security"
)

// Phase 192's subtask 3: every device's profile from its class's
// template, a disk's kept by name, a terminal's owner at login.

// TestDeviceTemplatesAsShipped holds the templates to VMS 7.1's
// (testdata/dev192's A01): eleven, in SHOW SECURITY's order, every one
// [SYSTEM]'s but MAILBOX, the creator's.
func TestDeviceTemplatesAsShipped(t *testing.T) {
	t.Parallel()

	want := []struct {
		name       string
		protection uint32
	}{
		{"DISK", 0xFE00}, {"TAPE", 0xFE00}, {"COMMUNICATION", 0xFF00}, {"TERMINAL", 0xFF00},
		{"CARDREADER", 0xFF00}, {"PRINTER", 0xFF00}, {"WORKSTATION", 0}, {"REALTIME", 0},
		{"BUS", 0xFF00}, {"MAILBOX", 0}, {"DEFAULT", 0},
	}

	got := defaultDeviceTemplates()
	if len(got) != len(want) {
		t.Fatalf("%d templates, want %d", len(got), len(want))
	}

	for i, w := range want {
		g := got[i]
		if g.name != w.name || g.profile.Protection != w.protection {
			t.Errorf("template %d: %s %04X, want %s %04X", i, g.name, g.profile.Protection, w.name, w.protection)
		}

		owner := uint32(security.SystemUIC)
		if w.name == "MAILBOX" {
			owner = creatorUIC
		}

		if g.profile.Owner != owner {
			t.Errorf("%s's owner %08X, want %08X", g.name, g.profile.Owner, owner)
		}
	}
}

// TestDeviceProfileFromTemplate: a device the table makes takes its
// class's template, a creator's template the device's own owner, as VMS
// 7.1 gave them (testdata/dev192's A02).
func TestDeviceProfileFromTemplate(t *testing.T) {
	t.Parallel()

	env, _ := fixture()
	system := uint32(security.SystemUIC)

	cases := []struct {
		device      string
		opts        iodev.DeviceOptions
		owner, prot uint32
	}{
		{"TTA3", iodev.DeviceOptions{DevClass: iodev.DeviceClassTT, OwnUIC: system}, system, 0xFF00},
		{"LPA0", iodev.DeviceOptions{DevClass: iodev.DeviceClassLP, OwnUIC: system}, system, 0xFF00},
		{"DUA5", iodev.DeviceOptions{DevClass: iodev.DeviceClassDisk}, system, 0xFE00},
		{"NLA0", iodev.DeviceOptions{DevClass: iodev.DeviceClassMailbox, OwnUIC: uic(1, 1)}, uic(1, 1), 0},
		{"MUA0", iodev.DeviceOptions{DevClass: dcTape}, system, 0xFE00},
		{"XYA0", iodev.DeviceOptions{DevClass: 200}, system, 0},
	}

	for _, c := range cases {
		env.Devices.Define(c.device, c.opts)

		p := env.DeviceProfile(c.device)
		if uint32(p.Owner) != c.owner || uint32(p.Protection) != c.prot || len(p.ACL) != 0 {
			t.Errorf("%s: owner %08X protection %04X ACL %v, want %08X %04X none",
				c.device, uint32(p.Owner), uint32(p.Protection), p.ACL, c.owner, c.prot)
		}

		d, _ := env.Devices.Find(c.device)
		if got := env.deviceProtection(d); got != c.prot {
			t.Errorf("%s: DVI$_VPROT %04X, want %04X", c.device, got, c.prot)
		}
	}
}

// TestDeviceProfileOutlivesRedefine: DEFINE/DEVICE of a device already
// in the table changes it in place and keeps its profile.
func TestDeviceProfileOutlivesRedefine(t *testing.T) {
	t.Parallel()

	env, _ := fixture()
	d := env.Devices.Define("TTA4", iodev.DeviceOptions{DevClass: iodev.DeviceClassTT})

	o := deviceObject{env: env, name: "TTA4"}
	if err := o.SetOwnerProtection(security.SystemUIC, 0xFB00); err != nil {
		t.Fatal(err)
	}

	env.Devices.Redefine("TTA4", iodev.DeviceOptions{DevClass: iodev.DeviceClassTT, DevBufSize: 132})

	if d.Security.Protection != 0xFB00 {
		t.Errorf("protection after Redefine %04X, want FB00", d.Security.Protection)
	}
}

// TestDiskProfileKept: a disk's changed profile is kept by name, so a
// drive made afterwards (or made again) takes it; a terminal's isn't.
func TestDiskProfileKept(t *testing.T) {
	t.Parallel()

	env, _ := fixture()

	// A drive nothing has made yet.
	if err := (deviceObject{env: env, name: "DUA6"}).SetOwnerProtection(security.SystemUIC, 0xEE00); err != nil {
		t.Fatal(err)
	}

	d := env.Devices.Define("DUA6", iodev.DeviceOptions{DevClass: iodev.DeviceClassDisk})
	if d.Security.Protection != 0xEE00 {
		t.Errorf("the drive made took %04X, want the kept EE00", d.Security.Protection)
	}

	// A drive that is there, changed, removed, and made again.
	(deviceObject{env: env, name: "DUA6"}).set(func(p *iodev.SecurityProfile) { p.Protection = 0xCC00 })
	env.Devices.Remove(d)

	d = env.Devices.Define("DUA6", iodev.DeviceOptions{DevClass: iodev.DeviceClassDisk})
	if d.Security.Protection != 0xCC00 {
		t.Errorf("the drive made again took %04X, want the kept CC00", d.Security.Protection)
	}

	// A terminal's change goes with the terminal.
	tt := env.Devices.Define("TTA5", iodev.DeviceOptions{DevClass: iodev.DeviceClassTT})
	(deviceObject{env: env, name: "TTA5"}).set(func(p *iodev.SecurityProfile) { p.Protection = 0 })
	env.Devices.Remove(tt)

	tt = env.Devices.Define("TTA5", iodev.DeviceOptions{DevClass: iodev.DeviceClassTT})
	if tt.Security.Protection != 0xFF00 {
		t.Errorf("a terminal made again took %04X, want the template's FF00", tt.Security.Protection)
	}
}

// TestTerminalProfileAtLogin: a login makes the user the terminal's
// owner, and its end puts the profile back as it was, a change the user
// made meanwhile undone.
func TestTerminalProfileAtLogin(t *testing.T) {
	t.Parallel()

	env, _ := fixture()
	rec := env.Devices.Define("TTA6", iodev.DeviceOptions{DevClass: iodev.DeviceClassTT, OwnUIC: uint32(security.SystemUIC)})
	term := &Terminal{sys: env.System, device: "TTA6"}

	user := uic(0o200, 1)
	term.loginProfile(rec, user)

	if rec.Security.Owner != user || rec.Security.Protection != 0xFF00 {
		t.Errorf("at login: owner %08X protection %04X, want %08X FF00", rec.Security.Owner, rec.Security.Protection, user)
	}

	rec.Security.Protection = 0

	term.logoutProfile()

	if rec.Security.Owner != uint32(security.SystemUIC) || rec.Security.Protection != 0xFF00 {
		t.Errorf("after logout: owner %08X protection %04X, want [1,4] FF00", rec.Security.Owner, rec.Security.Protection)
	}
}

// TestDeviceTemplateAccess: anyone may read the DEVICE class's templates
// (the world has R), but only the system and the owner change one: a
// user outside the system group is refused, as VMS 7.1 refused TESTER
// (testdata/dev192's E01).
func TestDeviceTemplateAccess(t *testing.T) {
	t.Parallel()

	env, _ := fixture()
	env.Process.UIC, env.Process.CurrentPrivileges = uic(0o200, 1), 0

	if _, _, templates, st := env.ShowClassSecurity("DEVICE"); st != ssNormal || len(templates) != 11 {
		t.Errorf("an ordinary user's SHOW: %08X, %d templates", st, len(templates))
	}

	err := env.ChangeDeviceTemplate("MAILBOX", func(s *DeviceSecurity) error { s.Protection = 0xFF00; return nil })
	if QueueErrorStatus(err) != ssNoPrivilege {
		t.Errorf("an ordinary user's change: %v, want SS$_NOPRIV", err)
	}

	if p := env.templateFor(iodev.DeviceClassMailbox).profile; p.Protection != 0 {
		t.Errorf("the MAILBOX template is %04X after a refused change", p.Protection)
	}
}
