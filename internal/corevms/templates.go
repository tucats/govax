package corevms

import (
	"strings"

	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/security"
)

// The security classes' own profiles and the DEVICE class's templates as
// SHOW and SET SECURITY/CLASS=SECURITY_CLASS reach them
// (docs/planning/PHASE-192 - device security.md, Decision 3).
//
// A security class is an object of the class SECURITY_CLASS, with a
// profile of its own: [SYSTEM], (S:RW,O:RW,G:R,W:R), VMS 7.1's for
// DEVICE and SECURITY_CLASS (testdata/dev192's A01) and, by the Guide to
// System Security (4.8.9), every class's. Reading a class needs read
// access to it, which the world has; changing one of its templates needs
// write or control access, which only the system and the owner have.

// classProtection is a security class's protection,
// (S:RW,O:RW,G:R,W:R): a set bit denies that access.
const classProtection = 0xEECC

// classProfile is every security class's profile.
func classProfile(name string) security.Profile {
	return security.Profile{Owner: security.SystemUIC, Protection: classProtection, Name: name}
}

// ClassTemplate is one of a security class's templates as SHOW
// SECURITY/CLASS=SECURITY_CLASS shows it.
type ClassTemplate struct {
	Name    string
	Profile security.Profile
}

// ShowClassSecurity is the security class name names, for SHOW
// SECURITY/CLASS=SECURITY_CLASS: its whole name, its own profile, and its
// templates: the DEVICE class's, as they are now; SECURITY_CLASS's one,
// DEFAULT, its own profile (A01). Other classes' templates aren't
// modelled and none are shown (unconfirmed: VMS 7.1 has them, but for
// FILE). A name that isn't a class's is SS$_NOCLASS; a process that may
// not read the class, SS$_NOPRIV.
func (env *Environment) ShowClassSecurity(name string) (string, security.Profile, []ClassTemplate, uint32) {
	c := classNamed(strings.TrimSpace(name))
	if c == nil {
		return "", security.Profile{}, nil, ssNoClass
	}

	p := classProfile(c.name)
	if !mayAny(env.Credentials(), p, security.Read, security.Control) {
		return "", security.Profile{}, nil, ssNoPrivilege
	}

	var templates []ClassTemplate

	switch c.name {
	case "DEVICE":
		for _, t := range env.deviceTemplates() {
			acl, _ := security.DecodeACL(t.profile.ACL)
			templates = append(templates, ClassTemplate{Name: t.name, Profile: security.Profile{
				Owner: security.UIC(t.profile.Owner), Protection: security.Protection(t.profile.Protection), ACL: acl,
			}})
		}
	case "SECURITY_CLASS":
		templates = []ClassTemplate{{Name: "DEFAULT", Profile: classProfile("DEFAULT")}}
	}

	return c.name, p, templates, ssNormal
}

// ChangeDeviceTemplate changes the DEVICE class's template called
// template ("" is DEFAULT, as SET SECURITY/PROFILE=TEMPLATE with no name
// means), for SET SECURITY/CLASS=SECURITY_CLASS/PROFILE=TEMPLATE=name
// DEVICE: change is given the template's profile to change. The process
// needs write or control access to the DEVICE class, else SS$_NOPRIV
// (VMS 7.1 refused TESTER so, E01); a name that isn't a template's is
// SS$_NOSUCHOBJECT (unconfirmed). A changed template reaches the devices
// made afterwards, not those there now (E01, the Guide's 4.8.3.5).
func (env *Environment) ChangeDeviceTemplate(template string, change func(*DeviceSecurity) error) error {
	class := classProfile("DEVICE")
	if !mayAny(env.Credentials(), class, security.Write, security.Control) {
		return queueStatus(ssNoPrivilege)
	}

	template = strings.ToUpper(strings.TrimSpace(template))
	if template == "" {
		template = "DEFAULT"
	}

	templates := env.deviceTemplates()

	i := -1

	for j, t := range templates {
		if t.name == template {
			i = j
		}
	}

	if i < 0 {
		return queueStatus(ssNoSuchObj)
	}

	old := templates[i].profile
	acl, _ := security.DecodeACL(old.ACL)
	s := DeviceSecurity{Owner: security.UIC(old.Owner), Protection: security.Protection(old.Protection), ACL: acl}

	if err := change(&s); err != nil {
		return err
	}

	if uint32(s.Owner) != old.Owner && !security.CanChangeOwner(env.Credentials(), class, s.Owner) {
		return queueStatus(ssNoPrivilege)
	}

	var data []byte
	for _, a := range s.ACL {
		data = append(data, a.Data...)
	}

	templates[i].profile = iodev.SecurityProfile{Owner: uint32(s.Owner), Protection: uint32(s.Protection), ACL: data}
	env.System.saveSecurityObjects()

	return nil
}
