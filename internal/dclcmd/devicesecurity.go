package dclcmd

import (
	"errors"
	"strings"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/govax/internal/vmserrors"
)

// SHOW SECURITY/CLASS=DEVICE and SET SECURITY/CLASS=DEVICE
// (docs/planning/PHASE-191 - containers and devices.md, Decision 17): a
// device's owner, protection, and ACL, read and changed through
// corevms's device profiles (ShowDeviceSecurity, ChangeDeviceSecurity),
// as VMS 7.1 showed them (testdata/mnt191's O02):
//
//	$ SHOW SECURITY/CLASS=DEVICE DUA2:
//
//	_SIMVAX$DUA2: object of class DEVICE
//	     Owner: [SYSTEM]
//	     Protection: (System: RWPL, Owner: RWPL, Group: R, World)
//	     Access Control List: <empty>
//
// A device's letters are R (read), W (write), P (physical I/O), and L
// (logical I/O); an ACE's access words READ, WRITE, PHYSICAL, LOGICAL,
// and CONTROL. A refusal is its condition alone, as a queue's is, and as
// VMS 7.1's SHOW SECURITY refused TESTER (testdata/dev192's A03). A disk's
// profile is kept across a restart, in SYS$SYSTEM:VMS$OBJECTS.DAT
// (corevms's objectsfile.go); other devices' are made again from their
// classes' templates (docs/planning/PHASE-192 - device security.md).

// isDeviceClass reports whether /CLASS's value names the DEVICE class.
func isDeviceClass(class string) bool {
	class = strings.ToUpper(strings.TrimSpace(class))

	return class != "" && strings.HasPrefix("DEVICE", class)
}

// showDeviceSecurity is SHOW SECURITY/CLASS=DEVICE device.
func (c *Context) showDeviceSecurity(spec string) error {
	if c.RTL == nil {
		return vmserrors.New(vmserrors.SS_NOSUCHDEV)
	}

	name, p, status := c.RTL.ShowDeviceSecurity(spec)
	if status != ssNormal {
		return queueCondition(status)
	}

	names := rightsNames{c}

	c.Printf("\n%s object of class DEVICE\n", name)
	c.Printf("     Owner: %s\n", security.IdentifierText(uint32(p.Owner), names))
	c.Printf("     Protection: %s\n", ProtectionDisplay(p.Protection, security.DeviceLetters))

	if len(p.ACL) == 0 {
		c.Printf("     Access Control List: <empty>\n")
	} else {
		c.Printf("     Access Control List:\n")

		for _, e := range p.ACL {
			c.Printf("          %s\n", security.FormatACE(e.Data, names, security.DeviceAccessNames))
		}
	}

	// A disk with a volume mounted on it shows the volume's profile
	// after its own, as VMS 7.1's did (testdata/dev192's A02 and D01).
	// A volume the process can't see shows nothing (unconfirmed).
	if c.ContainerSession != nil {
		if label, owner, protection, err := c.ContainerSession.VolumeProfile(spec); err == nil {
			c.printVolumeProfile(label, uint32(owner), protection)
		}
	}

	c.SetStatus(ssNormal)

	return nil
}

// setDeviceSecurity is SET SECURITY/CLASS=DEVICE device: /PROTECTION (a
// device's letters), /OWNER, /ACL with /AFTER, /REPLACE, and /DELETE,
// /DEFAULT (the template of the device's class, as a new device of the
// class has it), and /LOG. /LIKE, /EXCLUDE, and
// /BY_OWNER choose among files, and are DCL's CONFLICT here, as for a
// queue (unconfirmed).
func (c *Context) setDeviceSecurity(opts SecurityOptions) error {
	if opts.Like != "" || len(opts.Selection.Exclude) > 0 || opts.Selection.ByOwner != nil {
		return vmserrors.New(vmserrors.CLI_CONFLICT)
	}

	ch := &securityChange{opts: opts, names: rightsNames{c}, access: security.DeviceAccessNames, device: true}
	if c.RTL != nil {
		ch.creds = c.RTL.Credentials()
	}

	if err := ch.read(c); err != nil {
		return err
	}

	if c.RTL == nil {
		return vmserrors.New(vmserrors.SS_NOSUCHDEV)
	}

	report := &securityReport{c: c}

	for _, spec := range opts.Files {
		var missing []byte

		name, err := c.RTL.ChangeDeviceSecurity(spec, func(s *corevms.DeviceSecurity) error {
			var ok bool

			missing, ok = ch.changeDevice(s)
			if !ok {
				return errACEMissing
			}

			return nil
		})

		shown := strings.ToUpper(strings.TrimSpace(spec))

		switch {
		case errors.Is(err, errACEMissing):
			report.message(setNoSuchACE, "SET-W-NOSUCHACE, ACE for object "+shown+", does not exist")
			c.Printf("    %s\n", security.FormatACE(missing, ch.names, ch.access))
			report.message(setWriteErr, "SET-F-WRITEERR, error writing "+shown)
		case err != nil:
			return queueFailure(err)
		case opts.Log:
			report.message(setModified, "SET-I-MODIFIED, "+name+" modified")
		}
	}

	if err := report.result(); err != nil {
		return err
	}

	c.SetStatus(ssNormal)

	return nil
}

// changeDevice makes the options' change to a device's profile s. It
// returns false, with the entry, when an ACE the options name isn't
// there.
func (ch *securityChange) changeDevice(s *corevms.DeviceSecurity) ([]byte, bool) {
	opts := ch.opts

	if opts.Default && s.Template != nil {
		t := s.Template
		*s = *t
		s.Template = t
	}

	if opts.HasProtection {
		code := codeText(opts.Protection)
		if code == "" && s.Template != nil {
			s.Protection = s.Template.Protection
		} else {
			s.Protection, _ = security.ParseProtectionLetters(code, s.Protection, security.DeviceLetters)
		}
	}

	if opts.HasOwner {
		s.Owner = ch.owner
	}

	if opts.HasACL || opts.HasDelete {
		acl, missing, ok := ch.editACL(s.ACL)
		if !ok {
			return missing, false
		}

		s.ACL = acl
	}

	return nil, true
}

// mayUseDevice is MOUNT's and INITIALIZE's check of the device physical
// (Decision 17): read or control access to the drive under its profile,
// else refusal, the command's NOPRIV. Without a process (a bare Context)
// nothing is checked.
func (c *Context) mayUseDevice(physical string, refusal uint32) error {
	if c.RTL == nil || c.RTL.MayUseDevice(physical) {
		return nil
	}

	return mountFailure(refusal)
}
