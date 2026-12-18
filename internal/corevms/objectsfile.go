package corevms

import (
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/govax/internal/sysvol"
	"github.com/tucats/govax/internal/vmserrors"
)

// SYS$SYSTEM:VMS$OBJECTS.DAT, the security objects that outlive a boot
// (docs/planning/PHASE-192 - device security.md, Decision 7): each disk
// drive's profile once it has been changed, and each of the DEVICE
// class's templates that differs from VMS's as shipped. VMS 7.1 kept
// both across a reboot, and remade terminals and mailboxes
// (testdata/dev192's G01).
//
// The file is VMS's by name and govax's by content: VMS's record layout
// isn't in the manuals (unconfirmed). It is a sequential file of text
// records, the first a header, then one record an object, its fields
// separated by spaces:
//
//	GOVAX$OBJECTS 1
//	DISK DUA3 00010004 FA00 -
//	TEMPLATE TERMINAL 00010004 BF00 0C01000000...
//
// The kind (DISK or TEMPLATE), the name (the drive's, without its
// underscore or colon, or the template's), the owner UIC and the
// protection mask in hexadecimal, and the ACL's entries as VMS lays them
// out, in hexadecimal, or "-" for none.
//
// Only the system reads and writes it, through a session of its own with
// the system's credentials (objectsSession), whoever's change it records;
// it is owned by [SYSTEM] and protected (S:RWED,O:RWED,G,W),
// so that a user can't edit their way to a device. It is read when the
// system starts, before STARTUP.COM (LoadSecurityObjects).

// objectsName is the file's name in its directory, SYS$SYSTEM.
const objectsName = "VMS$OBJECTS.DAT"

// objectsHeader is the file's first record: its format's name and
// version.
const objectsHeader = "GOVAX$OBJECTS 1"

// objectsProtection is the file's protection: (S:RWED,O:RWED,G,W).
const objectsProtection = 0xFF00

// The kinds of record.
const (
	objectDisk     = "DISK"
	objectTemplate = "TEMPLATE"
)

// objectsSpec is the file's specification on the system volume
// mounted on device ("DUA0").
func objectsSpec(device string) string {
	return device + ":" + sysvol.SysExe + objectsName
}

// encodeObjects is the file's records for the kept disk profiles and the
// templates that differ from VMS's as shipped: the disks in order of
// their names, then the templates in their own order.
func encodeObjects(kept map[string]iodev.SecurityProfile, templates []deviceTemplate) [][]byte {
	records := [][]byte{[]byte(objectsHeader)}

	record := func(kind, name string, p iodev.SecurityProfile) {
		acl := "-"
		if len(p.ACL) > 0 {
			acl = strings.ToUpper(hex.EncodeToString(p.ACL))
		}

		records = append(records, fmt.Appendf(nil, "%s %s %08X %04X %s", kind, name, p.Owner, p.Protection&0xFFFF, acl))
	}

	names := make([]string, 0, len(kept))
	for name := range kept {
		names = append(names, name)
	}

	slices.Sort(names)

	for _, name := range names {
		record(objectDisk, name, kept[name])
	}

	shipped := defaultDeviceTemplates()

	for i, t := range templates {
		if i < len(shipped) && shipped[i].name == t.name && sameProfile(shipped[i].profile, t.profile) {
			continue
		}

		record(objectTemplate, t.name, t.profile)
	}

	return records
}

// sameProfile reports whether a and b are the same owner, protection,
// and ACL.
func sameProfile(a, b iodev.SecurityProfile) bool {
	return a.Owner == b.Owner && a.Protection == b.Protection && string(a.ACL) == string(b.ACL)
}

// errObjects is a file that isn't VMS$OBJECTS.DAT as govax writes it.
var errObjects = errors.New("not a file of security objects")

// decodeObjects is the kept disk profiles and the templates a file's
// records give: the templates VMS ships, with those the file names
// replaced. A record that can't be read is an error, and nothing from
// the file is used.
func decodeObjects(records [][]byte) (map[string]iodev.SecurityProfile, []deviceTemplate, error) {
	if len(records) == 0 || string(records[0]) != objectsHeader {
		return nil, nil, errObjects
	}

	kept := map[string]iodev.SecurityProfile{}
	templates := defaultDeviceTemplates()

	for n, rec := range records[1:] {
		fields := strings.Fields(string(rec))
		if len(fields) != 5 {
			return nil, nil, fmt.Errorf("%w: record %d", errObjects, n+2)
		}

		owner, err1 := strconv.ParseUint(fields[2], 16, 32)
		protection, err2 := strconv.ParseUint(fields[3], 16, 16)

		var acl []byte

		var err3 error
		if fields[4] != "-" {
			acl, err3 = hex.DecodeString(fields[4])
			if err3 == nil {
				_, err3 = security.DecodeACL(acl)
			}
		}

		if err1 != nil || err2 != nil || err3 != nil {
			return nil, nil, fmt.Errorf("%w: record %d", errObjects, n+2)
		}

		p := iodev.SecurityProfile{Owner: uint32(owner), Protection: uint32(protection), ACL: acl}

		switch fields[0] {
		case objectDisk:
			kept[fields[1]] = p

		case objectTemplate:
			i := slices.IndexFunc(templates, func(t deviceTemplate) bool { return t.name == fields[1] })
			if i < 0 {
				return nil, nil, fmt.Errorf("%w: record %d, template %s", errObjects, n+2, fields[1])
			}

			templates[i].profile = p

		default:
			return nil, nil, fmt.Errorf("%w: record %d", errObjects, n+2)
		}
	}

	return kept, templates, nil
}

// objectsSession is the session the system reads and writes the file
// through: its own, with the system's credentials (an rms.Session's
// without any), so that neither the user whose change it records nor a
// single-user govax's --user needs to reach SYS$SYSTEM.
func (sys *System) objectsSession() *rms.Session { return rms.NewSession(sys.Mounts) }

// LoadSecurityObjects reads VMS$OBJECTS.DAT from the system volume on
// device, as the system starts, before STARTUP.COM: the kept
// disk profiles and the templates. Every device already made, but a
// mailbox (whose profile its creator gave), takes its profile again from
// them, as it would have if the file had been read before it was made. A
// missing file is VMS's templates as shipped and no kept profiles; so is
// one that can't be read, whose error is returned for the operator.
func (sys *System) LoadSecurityObjects(device string) error {
	sys.keptProfiles, sys.templates = nil, nil
	s := sys.objectsSession()

	var failure error

	spec := objectsSpec(device)

	if names, err := s.Search(spec); err == nil && len(names) > 0 {
		records, _, err := s.ReadRecordFile(rms.FileLocation{Name: spec}, rms.TextRecords)
		if err == nil {
			var (
				kept      map[string]iodev.SecurityProfile
				templates []deviceTemplate
			)

			if kept, templates, err = decodeObjects(records); err == nil {
				sys.keptProfiles, sys.templates = kept, templates
			}
		}

		failure = err
	}

	if sys.Devices != nil {
		for _, d := range sys.Devices.All() {
			if d.DevClass == iodev.DeviceClassMailbox {
				continue
			}

			d.Security.Given = false
			sys.giveProfile(d)
		}
	}

	return failure
}

// saveSecurityObjects writes VMS$OBJECTS.DAT again, after a disk's
// profile or a template has changed: a new version, owned by [SYSTEM]
// and protected (S:RWED,O:RWED,G,W), and the old purged. A system with
// no system volume keeps its objects only until it stops; a write that
// fails is told to the operator.
func (sys *System) saveSecurityObjects() {
	if sys.Mounts == nil || sys.Mounts.System() == "" {
		return
	}

	s := sys.objectsSession()
	spec := objectsSpec(sys.Mounts.System())
	records := encodeObjects(sys.keptProfiles, sys.deviceTemplates())

	_, err := s.CreateRecordFileAs(rms.FileLocation{Name: spec}, rms.TextRecords, records,
		rms.ExplicitProfile{Owner: security.SystemUIC, Protection: rms.WholeProtection(objectsProtection)})
	if err == nil {
		_, err = s.Purge(spec, 1)
	}

	if err != nil {
		sys.reportSecurityFile(objectsName, "written", err)
	}
}

// reportSecurityFile tells the operator that file couldn't be read or
// written (what: "read", "written"), and why:
//
//	%GOVAX-W-OBJECTS, VMS$OBJECTS.DAT not read
//	-GOVAX-I-REASON, not a file of security objects: record 3
//
// fallback, if not nil, is given the lines when there is no operator to
// tell (PostOperatorReport).
func (sys *System) reportSecurityFile(file, what string, err error, fallback ...func([]string)) {
	lines := []string{
		"%" + vmserrors.New(vmserrors.GOVAX_OBJECTS, file, what).Error(),
		"-GOVAX-I-REASON, " + err.Error(),
	}

	var f func([]string)
	if len(fallback) > 0 {
		f = fallback[0]
	}

	sys.PostOperatorReport(lines, f)
}

// LoadSecurityFiles reads the security settings kept across a boot from
// the system volume on device, as the machine makes the System, before
// STARTUP.COM: VMS$OBJECTS.DAT (LoadSecurityObjects) and
// VMS$AUDIT_SERVER.DAT (loadAuditSettings). One that can't be read is
// told to the operator, fallback given the lines when there is none.
func (sys *System) LoadSecurityFiles(device string, fallback func([]string)) {
	if err := sys.LoadSecurityObjects(device); err != nil {
		sys.reportSecurityFile(objectsName, "read", err, fallback)
	}

	if err := sys.loadAuditSettings(device); err != nil {
		sys.reportSecurityFile(auditFileName, "read", err, fallback)
	}
}
