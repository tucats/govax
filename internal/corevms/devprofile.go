package corevms

import (
	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/security"
)

// Every device's security profile (docs/planning/PHASE-192 - device
// security.md, Decisions 1 and 2).
//
// A device's profile lives on its own record (iodev.Device.Security), so
// it goes with the device when the device goes (a mailbox deleted). The
// device table calls the System when it makes a device (DeviceTable.Made),
// and the System gives the new device its profile from its class's
// template: the DISK template for a disk, TERMINAL for a terminal, and so
// on, as VMS does when it configures a device.
//
// A disk's profile is also kept by name (System.keptProfiles), as VMS
// keeps disks' profiles in VMS$OBJECTS.DAT: a disk drive made afterwards
// (a container attached, a volume mounted) takes its kept profile rather
// than the template's, and SET SECURITY of a drive nothing has made yet
// is kept there for it.

// creatorUIC is [0,0], a template's owner that stands for the process
// that makes the device: the MAILBOX template's (VMS 7.1, testdata/dev192's
// A01).
const creatorUIC = 0

// deviceTemplate is one of the DEVICE class's templates: its name, the
// device classes (DC$_ codes) it is for, and the profile it gives them.
type deviceTemplate struct {
	name    string
	classes []iodev.DeviceClass
	profile iodev.SecurityProfile
}

// The device classes the templates name (VMS's $DCDEF) that govax has no
// constant of its own for.
const (
	dcTape        iodev.DeviceClass = 2
	dcSCOM        iodev.DeviceClass = 32
	dcCard        iodev.DeviceClass = 65
	dcWorkstation iodev.DeviceClass = 70
	dcRealtime    iodev.DeviceClass = 96
	dcBus         iodev.DeviceClass = 128
)

// Protection masks the templates use: a set bit denies that access.
const (
	protAllAccess    = 0x0000 // S:RWPL,O:RWPL,G:RWPL,W:RWPL
	protGroupRead    = 0xFE00 // S:RWPL,O:RWPL,G:R,W
	protSystemOwners = 0xFF00 // S:RWPL,O:RWPL,G,W
)

// defaultDeviceTemplates are the DEVICE class's templates as VMS 7.1
// shipped them, in the order SHOW SECURITY/CLASS=SECURITY_CLASS DEVICE
// lists them (testdata/dev192's A01, the Guide to System Security's
// 4.8.3.4). Every one is owned by [SYSTEM] but MAILBOX, whose owner is
// the creator. DEFAULT is for every class the others don't name.
func defaultDeviceTemplates() []deviceTemplate {
	system := uint32(security.SystemUIC)

	t := func(name string, owner, protection uint32, classes ...iodev.DeviceClass) deviceTemplate {
		return deviceTemplate{
			name:    name,
			classes: classes,
			profile: iodev.SecurityProfile{Owner: owner, Protection: protection},
		}
	}

	return []deviceTemplate{
		t("DISK", system, protGroupRead, iodev.DeviceClassDisk),
		t("TAPE", system, protGroupRead, dcTape),
		t("COMMUNICATION", system, protSystemOwners, dcSCOM),
		t("TERMINAL", system, protSystemOwners, iodev.DeviceClassTT),
		t("CARDREADER", system, protSystemOwners, dcCard),
		t("PRINTER", system, protSystemOwners, iodev.DeviceClassLP),
		t("WORKSTATION", system, protAllAccess, dcWorkstation),
		t("REALTIME", system, protAllAccess, dcRealtime),
		t("BUS", system, protSystemOwners, dcBus),
		t("MAILBOX", creatorUIC, protAllAccess, iodev.DeviceClassMailbox),
		t("DEFAULT", system, protAllAccess),
	}
}

// deviceTemplates are the System's templates, VMS's as shipped until
// they're changed.
func (sys *System) deviceTemplates() []deviceTemplate {
	if sys.templates == nil {
		sys.templates = defaultDeviceTemplates()
	}

	return sys.templates
}

// templateFor is the template a device of class takes: the one naming
// the class, else DEFAULT.
func (sys *System) templateFor(class iodev.DeviceClass) deviceTemplate {
	templates := sys.deviceTemplates()

	for _, t := range templates {
		for _, c := range t.classes {
			if c == class {
				return t
			}
		}
	}

	return templates[len(templates)-1]
}

// giveProfile gives d its security profile, if it hasn't one: a disk's
// kept profile, else its class's template's. A template owned by the
// creator gives the device's own owner, the UIC it was defined with (a
// mailbox's creator; NLA0:, [1,1], STARTUP.COM's).
func (sys *System) giveProfile(d *iodev.Device) {
	if d.Security.Given {
		return
	}

	if d.DevClass == iodev.DeviceClassDisk {
		if p, ok := sys.keptProfiles[d.Name]; ok {
			d.Security = p.Copy()
			d.Security.Given = true

			return
		}
	}

	p := sys.templateFor(d.DevClass).profile.Copy()
	if p.Owner == creatorUIC {
		p.Owner = d.OwnUIC
	}

	p.Given = true
	d.Security = p

	if env := sys.consoleUser; env != nil && d.Name == sys.ConsoleDevice() {
		env.ownTerminal(d)
	}
}

// OwnConsoleTerminal makes env, a process logged in at the console
// without a session's login (a single-user govax's process 1), the owner
// of the console's terminal, as a login at a terminal line is
// (Terminal.loginProfile): its owner process, its owner UIC, and its
// profile's owner, so that the user's own programs may read and write it
// ($QIO asks its profile) and another's are refused it. A terminal the
// device table doesn't have yet gets them when it is made.
func (env *Environment) OwnConsoleTerminal() {
	sys := env.System
	sys.consoleUser = env

	if d, found := sys.findDevice(sys.ConsoleDevice()); found {
		env.ownTerminal(d)
	}
}

// ownTerminal makes env the owner of its terminal d.
func (env *Environment) ownTerminal(d *iodev.Device) {
	d.PID, d.OwnUIC = env.Process.PID, env.Process.UIC
	d.Security.Owner = env.Process.UIC
}

// watchDevices has the System give a profile to every device its table
// makes from now on, and to every device already there without one.
func (sys *System) watchDevices() {
	if sys.Devices == nil {
		return
	}

	sys.Devices.Made = sys.giveProfile

	for _, d := range sys.Devices.All() {
		sys.giveProfile(d)
	}
}

// keepProfile keeps a disk's profile by name, as VMS$OBJECTS.DAT keeps
// it, for the drive made afterwards.
func (sys *System) keepProfile(name string, p iodev.SecurityProfile) {
	if sys.keptProfiles == nil {
		sys.keptProfiles = map[string]iodev.SecurityProfile{}
	}

	p = p.Copy()
	p.Given = false
	sys.keptProfiles[name] = p
}

// startingDriveProfile is the profile of a disk drive nothing has made
// yet: its kept profile, else the DISK template's.
func (sys *System) startingDriveProfile(name string) iodev.SecurityProfile {
	if p, ok := sys.keptProfiles[name]; ok {
		return p.Copy()
	}

	return sys.templateFor(iodev.DeviceClassDisk).profile.Copy()
}

// findDevice is the device called name in the System's table; none if
// the System has no table (a test's).
func (sys *System) findDevice(name string) (*iodev.Device, bool) {
	if sys.Devices == nil {
		return nil, false
	}

	return sys.Devices.Find(name)
}

// loginProfile makes the user whose UIC is uic the owner of the terminal
// whose device record is rec, as LOGINOUT does on VMS, keeping the
// profile it had to put back at the session's end (the Guide to System
// Security's 4.8.3.5). Its protection and ACL don't change.
func (t *Terminal) loginProfile(rec *iodev.Device, uic uint32) {
	if t.sys != nil {
		t.sys.giveProfile(rec)
	}

	if !t.held {
		t.saved, t.held = rec.Security.Copy(), true
	}

	rec.Security.Owner = uic
}

// logoutProfile puts back the terminal's profile from before its login.
func (t *Terminal) logoutProfile() {
	if !t.held || t.sys == nil {
		return
	}

	t.held = false

	if rec, found := t.sys.findDevice(t.device); found {
		rec.Security = t.saved.Copy()
	}
}
