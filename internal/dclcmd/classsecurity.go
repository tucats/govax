package dclcmd

import (
	"strings"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/govax/internal/vmserrors"
)

// SHOW SECURITY/CLASS=SECURITY_CLASS and SET SECURITY/CLASS=SECURITY_CLASS
// /PROFILE=TEMPLATE=name (docs/planning/PHASE-192 - device security.md,
// Decision 3): a security class's own profile and its templates, the
// DEVICE class's the profiles new devices take, as VMS 7.1 showed them
// (testdata/dev192's A01):
//
//	$ SHOW SECURITY/CLASS=SECURITY_CLASS DEVICE
//
//	DEVICE object of class SECURITY_CLASS
//	     Owner: [SYSTEM]
//	     Protection: (System: RW, Owner: RW, Group: R, World: R)
//	     Access Control List: <empty>
//
//	  Template: DISK
//	     Owner: [SYSTEM]
//	     Protection: (System: RWPL, Owner: RWPL, Group: R, World)
//	     Access Control List: <empty>
//	...
//
// A class's letters are R and W; a device template's, a device's.

// isSecurityClass reports whether /CLASS's value names the SECURITY_CLASS
// class.
func isSecurityClass(class string) bool {
	class = strings.ToUpper(strings.TrimSpace(class))

	return len(class) >= 2 && strings.HasPrefix("SECURITY_CLASS", class)
}

// showClassSecurity is SHOW SECURITY/CLASS=SECURITY_CLASS class.
func (c *Context) showClassSecurity(spec string) error {
	if c.RTL == nil {
		return vmserrors.New(vmserrors.CLI_NOVAX)
	}

	name, p, templates, status := c.RTL.ShowClassSecurity(spec)
	if status != ssNormal {
		return queueCondition(status)
	}

	c.Printf("\n%s object of class SECURITY_CLASS\n", name)
	c.showProfileLines("     ", p)

	for _, t := range templates {
		c.Printf("\n  Template: %s\n", t.Name)
		c.showProfileLines("     ", t.Profile)
	}

	c.SetStatus(ssNormal)

	return nil
}

// showProfileLines writes a profile's owner, protection (a device's
// letters), and ACL, each line after indent, as SHOW SECURITY does.
func (c *Context) showProfileLines(indent string, p security.Profile) {
	names := rightsNames{c}

	c.Printf("%sOwner: %s\n", indent, security.IdentifierText(uint32(p.Owner), names))
	c.Printf("%sProtection: %s\n", indent, ProtectionDisplay(p.Protection, security.DeviceLetters))

	if len(p.ACL) == 0 {
		c.Printf("%sAccess Control List: <empty>\n", indent)

		return
	}

	c.Printf("%sAccess Control List:\n", indent)

	for _, e := range p.ACL {
		c.Printf("%s     %s\n", indent, security.FormatACE(e.Data, names, security.DeviceAccessNames))
	}
}

// setClassSecurity is SET SECURITY/CLASS=SECURITY_CLASS: with
// /PROFILE=TEMPLATE[=name], one of the DEVICE class's templates changed
// by /PROTECTION, /OWNER, and /ACL (with /AFTER, /REPLACE, /DELETE), for
// the devices made afterwards. A class's own profile, and other classes'
// templates, aren't changed here (unconfirmed what VMS 7.1 lets one do
// with them): SS$_NOPRIV, as a read-only object's change is.
func (c *Context) setClassSecurity(opts SecurityOptions) error {
	if c.RTL == nil {
		return vmserrors.New(vmserrors.CLI_NOVAX)
	}

	if opts.Like != "" || opts.Default || len(opts.Selection.Exclude) > 0 || opts.Selection.ByOwner != nil {
		return vmserrors.New(vmserrors.CLI_CONFLICT)
	}

	ch := &securityChange{opts: opts, names: rightsNames{c}, access: security.DeviceAccessNames, letters: security.DeviceLetters}
	ch.creds = c.RTL.Credentials()

	if err := ch.read(c); err != nil {
		return err
	}

	for _, spec := range opts.Files {
		class := strings.ToUpper(strings.TrimSpace(spec))

		if !opts.HasProfile || !strings.HasPrefix("DEVICE", class) || class == "" {
			if _, _, _, st := c.RTL.ShowClassSecurity(spec); st != ssNormal {
				return queueCondition(st)
			}

			return queueCondition(ssNOPRIV)
		}

		var missing []byte

		err := c.RTL.ChangeDeviceTemplate(opts.Template, func(s *corevms.DeviceSecurity) error {
			var ok bool

			missing, ok = ch.changeDevice(s)
			if !ok {
				return errACEMissing
			}

			return nil
		})
		if err != nil {
			if missing != nil {
				c.Printf("%%SET-W-NOSUCHACE, ACE for object %s, does not exist\n", class)
				c.Printf("    %s\n", security.FormatACE(missing, ch.names, ch.access))
			}

			return queueFailure(err)
		}
	}

	c.SetStatus(ssNormal)

	return nil
}
