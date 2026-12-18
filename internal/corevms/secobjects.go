package corevms

import (
	"errors"
	"strings"

	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/security"
)

// The objects other than files whose profiles $GET_SECURITY and
// $SET_SECURITY reach (docs/planning/PHASE-93 - file protection.md,
// subtask 13b): devices, volumes, logical name tables, and security
// classes. Only a device's profile may be changed; the others are read.

// deviceObject is a device as a security object: its profile is the
// device record's (devprofile.go), or, for a disk drive nothing has made
// yet, the profile kept for it.
type deviceObject struct {
	env  *Environment
	name string // the device's name, DUA1
}

// profile is a copy of the device's profile.
func (d deviceObject) profile() iodev.SecurityProfile {
	if dev, found := d.env.findDevice(d.name); found {
		d.env.giveProfile(dev)

		return dev.Security.Copy()
	}

	return d.env.startingDriveProfile(d.name)
}

// DeviceProfile is the profile of the device called name (DUA1), for
// $CHECK_ACCESS.
func (env *Environment) DeviceProfile(name string) security.Profile {
	return deviceObject{env: env, name: strings.TrimSuffix(strings.TrimPrefix(name, "_"), ":")}.Profile()
}

func (d deviceObject) Profile() security.Profile {
	p := d.profile()
	acl, _ := security.DecodeACL(p.ACL)

	return security.Profile{Owner: security.UIC(p.Owner), Protection: security.Protection(p.Protection), ACL: acl, Name: d.name}
}

func (d deviceObject) ACL() []byte { return d.profile().ACL }

// MayRead is $GET_SECURITY's check of a device, read or control access,
// with its alarm (VMS 7.1's named READ: testdata/dev192's H04).
func (d deviceObject) MayRead() bool {
	return d.env.deviceAccess(d.name, d.Profile(), eventGetSecurity, security.Read, security.Control)
}

// MayChange is $SET_SECURITY's check of a device, control access.
func (d deviceObject) MayChange() bool {
	return d.env.deviceAccess(d.name, d.Profile(), eventSetSecurity, security.Control)
}

// set changes the device's profile. A disk's changed profile is kept by
// name too, for the drive made afterwards; a drive nothing has made yet
// has only that.
func (d deviceObject) set(change func(*iodev.SecurityProfile)) {
	p := d.profile()
	change(&p)
	p.Given = true

	dev, found := d.env.findDevice(d.name)
	if found {
		dev.Security = p.Copy()
	}

	if !found || dev.DevClass == iodev.DeviceClassDisk {
		d.env.keepProfile(d.name, p)
		d.env.System.saveSecurityObjects()
	}
}

func (d deviceObject) SetACL(acl []byte) error {
	d.set(func(p *iodev.SecurityProfile) { p.ACL = append([]byte(nil), acl...) })

	return nil
}

func (d deviceObject) SetOwnerProtection(owner security.UIC, protection security.Protection) error {
	if uint32(owner) != d.profile().Owner && !security.CanChangeOwner(d.env.Credentials(), d.Profile(), owner) {
		return errNoChange
	}

	d.set(func(p *iodev.SecurityProfile) { p.Owner, p.Protection = uint32(owner), uint32(protection) })

	return nil
}

// errNoChange is a change the process may not make.
var errNoChange = errors.New("corevms: no privilege for the change")

// mayAny reports whether c has any of wants to an object with profile p.
func mayAny(c security.Credentials, p security.Profile, wants ...security.Access) bool {
	for _, w := range wants {
		if security.Check(c, p, w).Granted {
			return true
		}
	}

	return false
}

// findDeviceObject is the device name names: its device part, through
// its logical names (PROT93$DISK:[SEC93.GET]G1.DAT is DUA1's; so is
// PROT93$DISK with no colon, as VMS 7.1 took it). Its OBJECT_NAME is the
// device's full name, _node$DUA1:.
func findDeviceObject(env *Environment, name string) (securityObject, string, uint32) {
	device := strings.TrimSpace(name)
	if i := strings.IndexByte(device, ':'); i >= 0 {
		device = device[:i]
	}

	physical, st := env.deviceName(device + ":")
	if st != 0 {
		return nil, "", st
	}

	// A drive nothing has made yet (one of the eight a controller has from
	// the start) has a profile too, the default until one is set; asking
	// for it doesn't make the drive, so that a container attached
	// afterwards still chooses its type (FindDrive would make it empty).
	bare := strings.TrimSuffix(strings.TrimPrefix(physical, "_"), ":")
	if d, found := env.Devices.Find(bare); found {
		return deviceObject{env: env, name: d.Name}, nodeDeviceName(env, d), ssNormal
	}

	if !StartingDrive(bare) {
		return nil, "", ssNoSuchDev
	}

	if i := strings.LastIndexByte(bare, '$'); i >= 0 {
		bare = bare[i+1:]
	}

	bare = strings.ToUpper(bare)

	return deviceObject{env: env, name: bare}, "_" + env.NodeName + "$" + bare + ":", ssNormal
}

// DeviceSecurity is a device's security profile as SET SECURITY/CLASS=
// DEVICE changes it (ChangeDeviceSecurity). Template is the profile the
// device's class's template gives, what /PROFILE=DEFAULT puts back; it is
// for reading, and its own Template is nil.
type DeviceSecurity struct {
	Owner      security.UIC
	Protection security.Protection
	ACL        []security.ACE
	Template   *DeviceSecurity
}

// ShowDeviceSecurity is the profile of the device name names, for SHOW
// SECURITY/CLASS=DEVICE (docs/planning/PHASE-191 - containers and
// devices.md, Decision 17): the device's full name (_NODE$DUA2:) and its
// profile, if the process may read it (read or control access), else
// SS$_NOPRIV; a device the system hasn't is SS$_NOSUCHDEV, and a name
// that isn't a device's SS$_IVDEVNAM.
func (env *Environment) ShowDeviceSecurity(name string) (string, security.Profile, uint32) {
	o, full, st := findDeviceObject(env, name)
	if st != ssNormal {
		return "", security.Profile{}, st
	}

	if !o.MayRead() {
		return "", security.Profile{}, ssNoPrivilege
	}

	return full, o.Profile(), ssNormal
}

// ChangeDeviceSecurity changes the profile of the device name names, for
// SET SECURITY/CLASS=DEVICE, as $SET_SECURITY does: change is given the
// profile to change; the process needs control access, and to give the
// device to another owner what security.CanChangeOwner asks; else
// SS$_NOPRIV. It returns the device's full name, or the status that
// refused it.
func (env *Environment) ChangeDeviceSecurity(name string, change func(*DeviceSecurity) error) (string, error) {
	o, full, st := findDeviceObject(env, name)
	if st != ssNormal {
		return "", queueStatus(st)
	}

	d := o.(deviceObject)
	if !d.MayChange() {
		return "", queueStatus(ssNoPrivilege)
	}

	old := d.Profile()
	s := DeviceSecurity{Owner: old.Owner, Protection: old.Protection, ACL: old.ACL, Template: env.deviceTemplate(d)}

	if err := change(&s); err != nil {
		return "", err
	}

	if s.Owner != old.Owner && !security.CanChangeOwner(env.Credentials(), old, s.Owner) {
		return "", queueStatus(ssNoPrivilege)
	}

	var acl []byte
	for _, a := range s.ACL {
		acl = append(acl, a.Data...)
	}

	d.set(func(p *iodev.SecurityProfile) {
		p.Owner, p.Protection, p.ACL = uint32(s.Owner), uint32(s.Protection), acl
	})

	return full, nil
}

// deviceTemplate is the profile d's class's template gives it, as SET
// SECURITY/PROFILE=DEFAULT puts it back: a template owned by the creator
// gives the device's own owner.
func (env *Environment) deviceTemplate(d deviceObject) *DeviceSecurity {
	class := iodev.DeviceClassDisk
	owner := uint32(0)

	if dev, found := env.findDevice(d.name); found {
		class, owner = dev.DevClass, dev.OwnUIC
	}

	p := env.templateFor(class).profile
	if p.Owner == creatorUIC {
		p.Owner = owner
	}

	return &DeviceSecurity{Owner: security.UIC(p.Owner), Protection: security.Protection(p.Protection)}
}

// MayUseDevice reports whether the process has read or control access to
// the device name names (DUA2), as MOUNT and INITIALIZE ask of a drive
// (Decision 17): its profile checked under the usual rules, the system
// group's, SYSPRV's, BYPASS's, GRPPRV's, and the owner's. A device the
// system hasn't is left to the command, true.
func (env *Environment) MayUseDevice(name string) bool {
	o, _, st := findDeviceObject(env, name)
	if st != ssNormal {
		return true
	}

	d, ok := o.(deviceObject)
	if !ok {
		return o.MayRead()
	}

	return env.deviceAccess(d.name, d.Profile(), eventUse, security.Read, security.Control)
}

// readOnlyObject is an object whose profile is read and never changed
// here: a volume (whose protection govax shows and doesn't enforce, the
// review's answer 4), a logical name table, or a security class.
type readOnlyObject struct{ profile security.Profile }

func (o readOnlyObject) Profile() security.Profile { return o.profile }
func (o readOnlyObject) ACL() []byte               { return nil }
func (o readOnlyObject) MayRead() bool             { return true }
func (o readOnlyObject) MayChange() bool           { return false }
func (o readOnlyObject) SetACL([]byte) error       { return errNoChange }

func (o readOnlyObject) SetOwnerProtection(security.UIC, security.Protection) error {
	return errNoChange
}

// findVolumeObject is the volume on name's device: its label (its
// OBJECT_NAME), owner, and protection.
func findVolumeObject(env *Environment, name string) (securityObject, string, uint32) {
	if env.Session == nil {
		return nil, "", ssNoSuchObj
	}

	device := strings.TrimSpace(name)
	if i := strings.IndexByte(device, ':'); i >= 0 {
		device = device[:i]
	}

	label, owner, protection, err := env.Session.VolumeProfile(device + ":")
	if err != nil {
		return nil, "", ssNoSuchDev
	}

	return readOnlyObject{security.Profile{Owner: owner, Protection: protection}}, label, ssNormal
}

// findTableObject is the logical name table called name, with its own
// owner and protection (lnm's profile.go: VMS 7.1's LNM$SYSTEM_TABLE was
// [1,4] and (S:RWC,O:RWC,G:R,W:R), case 417).
func findTableObject(env *Environment, name string) (securityObject, string, uint32) {
	if env.Logicals == nil {
		return nil, "", ssNoSuchObj
	}

	name = strings.ToUpper(strings.TrimSpace(name))

	for _, t := range env.Logicals.Tables() {
		if !strings.EqualFold(t.Name, name) {
			continue
		}

		p := security.Profile{Owner: security.UIC(t.Owner), Protection: security.Protection(t.Protection), Name: t.Name}

		return readOnlyObject{p}, t.Name, ssNormal
	}

	return nil, "", ssNoSuchObj
}

// findClassObject is the security class called name, its OBJECT_NAME its
// whole name; a name that isn't a class's is SS$_NOCLASS (VMS 7.1's for a
// file's name). Its profile is [SYSTEM]'s, (S:RW,O:RW,G:R,W:R), as VMS
// 7.1 showed DEVICE's and SECURITY_CLASS's (testdata/dev192's A01;
// templates.go).
func findClassObject(_ *Environment, name string) (securityObject, string, uint32) {
	c := classNamed(name)
	if c == nil {
		return nil, "", ssNoClass
	}

	return readOnlyObject{classProfile(c.name)}, c.name, ssNormal
}
