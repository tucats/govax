package corevms

import (
	"bytes"
	"errors"
	"strings"

	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/security"
)

// The objects other than files whose profiles $GET_SECURITY and
// $SET_SECURITY reach (docs/planning/PHASE-93 - file protection.md,
// subtask 13b): devices, volumes, logical name tables, and security
// classes. A device's and a volume's profiles may be changed; the others
// are read.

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
// here: a logical name table or a security class.
type readOnlyObject struct{ profile security.Profile }

func (o readOnlyObject) Profile() security.Profile { return o.profile }
func (o readOnlyObject) ACL() []byte               { return nil }
func (o readOnlyObject) MayRead() bool             { return true }
func (o readOnlyObject) MayChange() bool           { return false }
func (o readOnlyObject) SetACL([]byte) error       { return errNoChange }

func (o readOnlyObject) SetOwnerProtection(security.UIC, security.Protection) error {
	return errNoChange
}

// volumeObject is a mounted volume as a security object (docs/planning/
// PHASE-194 - SET VOLUME.md, Decision 8): its owner and protection the
// home block's, its ACL SECURITY.SYS's, each read afresh, and a change
// written to both (rms's ChangeVolumeSecurity).
type volumeObject struct {
	env  *Environment
	spec string // the device, DUA2:
}

// findVolumeObject is the volume mounted on name's device (a device name
// or a logical name for one; anything after its colon is ignored). Its
// OBJECT_NAME is the volume's label. A device with nothing mounted is
// SS$_NOSUCHDEV.
func findVolumeObject(env *Environment, name string) (securityObject, string, uint32) {
	if env.Session == nil {
		return nil, "", ssNoSuchObj
	}

	device := strings.TrimSpace(name)
	if i := strings.IndexByte(device, ':'); i >= 0 {
		device = device[:i]
	}

	v := volumeObject{env: env, spec: device + ":"}

	o, err := env.Session.VolumeObject(v.spec)
	if err != nil {
		return nil, "", ssNoSuchDev
	}

	return v, o.Label, ssNormal
}

func (v volumeObject) Profile() security.Profile {
	o, err := v.env.Session.VolumeObject(v.spec)
	if err != nil {
		return security.Profile{}
	}

	return o.Profile
}

func (v volumeObject) ACL() []byte {
	var acl []byte
	for _, a := range v.Profile().ACL {
		acl = append(acl, a.Data...)
	}

	return acl
}

// MayRead lets any process read a volume's profile, as govax always has
// (unconfirmed: the probe read volumes' profiles only as SYSTEM).
func (v volumeObject) MayRead() bool { return true }

// MayChange is control of the volume: its owner, a system user, an ACL's
// CONTROL, or VOLPRO (with SYSNAM for a volume mounted /SYSTEM), rms's
// MayControlVolume (testdata/vol194's E cases). The check raises the
// $SET_SECURITY alarm that SET AUDIT/ALARM=ACCESS's VOLUME class or an
// alarm ACE asks for, as a device's does; the alarm names the volume by
// its label and no privilege among its conditions (unconfirmed: the
// probe raised no volume alarm).
func (v volumeObject) MayChange() bool {
	o, err := v.env.Session.VolumeObject(v.spec)
	if err != nil {
		return false
	}

	ok, err := v.env.Session.MayControlVolume(v.spec)
	if err != nil {
		return false
	}

	check := accessCheck{granted: ok, access: security.Control, conditions: []string{"FAILURE"}}
	if ok {
		check.conditions = []string{"SUCCESS"}
	}

	v.env.raiseClassAlarm("VOLUME", security.VolumeLetters, o.Label, o.Profile, eventSetSecurity, check)

	return ok
}

func (v volumeObject) SetACL(acl []byte) error {
	if acl == nil {
		acl = []byte{}
	}

	return v.env.Session.ChangeVolumeSecurity(v.spec, rms.VolumeSecurityChange{ACL: acl})
}

// SetOwnerProtection gives the volume owner and protection. A new owner
// is one the process may give, as for a device (security.CanChangeOwner).
func (v volumeObject) SetOwnerProtection(owner security.UIC, protection security.Protection) error {
	p := v.Profile()
	if owner != p.Owner && !security.CanChangeOwner(v.env.Credentials(), p, owner) {
		return errNoChange
	}

	return v.env.Session.ChangeVolumeSecurity(v.spec, rms.VolumeSecurityChange{Owner: &owner, Protection: &protection})
}

// ChangeVolumeSecurity changes the profile of the volume mounted on the
// device name names, for SET SECURITY/CLASS=VOLUME, as $SET_SECURITY
// does (docs/planning/PHASE-194 - SET VOLUME.md, Decision 8): change is
// given the profile (owner and protection the home block's, the ACL
// SECURITY.SYS's; no Template); the process needs control of the volume
// (volumeObject's MayChange, with its alarm), and to give the volume to
// another owner what security.CanChangeOwner asks; else SS$_NOPRIV. Only
// what change altered is written, so a mount's own owner or protection
// isn't written to the volume. It returns the volume's label, or the
// status that refused it: SS$_NOSUCHDEV for a device with nothing
// mounted, an rms.VolumeWriteLockedError for a volume mounted /NOWRITE.
func (env *Environment) ChangeVolumeSecurity(name string, change func(*DeviceSecurity) error) (string, error) {
	o, label, st := findVolumeObject(env, name)
	if st != ssNormal {
		return "", queueStatus(st)
	}

	v := o.(volumeObject)
	if !v.MayChange() {
		return "", queueStatus(ssNoPrivilege)
	}

	old := v.Profile()
	s := DeviceSecurity{Owner: old.Owner, Protection: old.Protection, ACL: old.ACL}

	if err := change(&s); err != nil {
		return "", err
	}

	if s.Owner != old.Owner && !security.CanChangeOwner(env.Credentials(), old, s.Owner) {
		return "", queueStatus(ssNoPrivilege)
	}

	var ch rms.VolumeSecurityChange

	if s.Owner != old.Owner {
		ch.Owner = &s.Owner
	}

	if s.Protection != old.Protection {
		ch.Protection = &s.Protection
	}

	acl := []byte{}
	for _, a := range s.ACL {
		acl = append(acl, a.Data...)
	}

	if !bytes.Equal(acl, v.ACL()) {
		ch.ACL = acl
	}

	if ch.Owner == nil && ch.Protection == nil && ch.ACL == nil {
		return label, nil
	}

	return label, env.Session.ChangeVolumeSecurity(v.spec, ch)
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
