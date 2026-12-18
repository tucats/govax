package corevms

import (
	"fmt"
	"slices"
	"strings"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/govax/internal/sysvol"
)

// SYS$MANAGER:VMS$AUDIT_SERVER.DAT, SET AUDIT's settings kept across a
// boot ("Values set by the command are saved so it is unnecessary to set
// them each time the system starts up", the DCL Dictionary; VMS 7.1 kept
// them, testdata/dev192's G01). VMS's file by name, govax's by content
// (docs/planning/PHASE-192 - device security.md, Decision 9), kept as
// VMS$OBJECTS.DAT is (objectsfile.go): written on each SET AUDIT, read
// as the machine makes the System, [SYSTEM]'s and (S:RWED,O:RWED,G,W).
// Text records, the first a header, then one record an event enabled:
//
//	GOVAX$AUDIT 1
//	ALARM FLAG ACL
//	ALARM OPTION BREAKIN DIALUP
//	ALARM ACCESS DEVICE FAILURE READ
//	AUDIT OTHER DEVICE CREATE
//
// A missing file is VMS 7.1's settings as shipped.

// auditFileName is the file's name in its directory, SYS$MANAGER.
const auditFileName = "VMS$AUDIT_SERVER.DAT"

// auditHeader is the file's first record.
const auditHeader = "GOVAX$AUDIT 1"

// auditFileSpec is the file's specification on the system volume
// mounted on device.
func auditFileSpec(device string) string {
	return device + ":" + sysvol.SysMgr + auditFileName
}

// encodeAudit is the file's records for the alarms' and audits' events.
func encodeAudit(alarms, audits *auditEvents) [][]byte {
	records := [][]byte{[]byte(auditHeader)}

	for _, set := range []struct {
		kind   string
		events *auditEvents
	}{{"ALARM", alarms}, {"AUDIT", audits}} {
		e := set.events

		for _, f := range auditFlags {
			if e.flags[f] {
				records = append(records, fmt.Appendf(nil, "%s FLAG %s", set.kind, f))
			}
		}

		for _, o := range auditOptions {
			for _, v := range o.values {
				if e.options[o.keyword][v] {
					records = append(records, fmt.Appendf(nil, "%s OPTION %s %s", set.kind, o.keyword, v))
				}
			}
		}

		for _, class := range auditClasses {
			c := e.classes[class]
			if c == nil {
				continue
			}

			for _, cond := range accessConditions {
				for _, a := range accessesOf(class) {
					if c.access[cond][a] {
						records = append(records, fmt.Appendf(nil, "%s ACCESS %s %s %s", set.kind, class, cond, a))
					}
				}
			}

			for _, o := range otherEvents {
				if c.other[o] {
					records = append(records, fmt.Appendf(nil, "%s OTHER %s %s", set.kind, class, o))
				}
			}
		}
	}

	return records
}

// decodeAudit is the alarms' and audits' events a file's records give. A
// record it can't read is an error, and nothing from the file is used.
func decodeAudit(records [][]byte) (alarms, audits *auditEvents, err error) {
	if len(records) == 0 || string(records[0]) != auditHeader {
		return nil, nil, fmt.Errorf("not a file of audit settings")
	}

	alarms, audits = newAuditEvents(), newAuditEvents()

	for n, rec := range records[1:] {
		bad := fmt.Errorf("not a file of audit settings: record %d", n+2)
		f := strings.Fields(string(rec))

		if len(f) < 3 {
			return nil, nil, bad
		}

		var e *auditEvents

		switch f[0] {
		case "ALARM":
			e = alarms
		case "AUDIT":
			e = audits
		default:
			return nil, nil, bad
		}

		switch {
		case f[1] == "FLAG" && len(f) == 3 && slices.Contains(auditFlags, f[2]):
			e.flags[f[2]] = true

		case f[1] == "OPTION" && len(f) == 4:
			i := slices.IndexFunc(auditOptions, func(o auditOption) bool { return o.keyword == f[2] })
			if i < 0 || !slices.Contains(auditOptions[i].values, f[3]) {
				return nil, nil, bad
			}

			e.setOption(f[2], f[3], true)

		case f[1] == "ACCESS" && len(f) == 5 && slices.Contains(auditClasses, f[2]) &&
			slices.Contains(accessConditions, f[3]) && slices.Contains(accessesOf(f[2]), f[4]):
			e.setAccess(f[2], f[3], f[4], true)

		case f[1] == "OTHER" && len(f) == 4 && slices.Contains(auditClasses, f[2]) && slices.Contains(otherEvents, f[3]):
			e.setOther(f[2], f[3], true)

		default:
			return nil, nil, bad
		}
	}

	return alarms, audits, nil
}

// loadAuditSettings reads VMS$AUDIT_SERVER.DAT from the system volume on
// device: missing, the settings as shipped; one that can't be read, the
// same, and its error returned for the operator.
func (sys *System) loadAuditSettings(device string) error {
	sys.alarms, sys.audits = nil, nil

	s := sys.objectsSession()
	spec := auditFileSpec(device)

	names, err := s.Search(spec)
	if err != nil || len(names) == 0 {
		return nil
	}

	records, _, err := s.ReadRecordFile(rms.FileLocation{Name: spec}, rms.TextRecords)
	if err != nil {
		return err
	}

	alarms, audits, err := decodeAudit(records)
	if err != nil {
		return err
	}

	sys.alarms, sys.audits = alarms, audits

	return nil
}

// saveAuditSettings writes VMS$AUDIT_SERVER.DAT again after a SET AUDIT,
// as saveSecurityObjects writes its file.
func (sys *System) saveAuditSettings() {
	if sys.Mounts == nil || sys.Mounts.System() == "" {
		return
	}

	s := sys.objectsSession()
	spec := auditFileSpec(sys.Mounts.System())
	records := encodeAudit(sys.alarmEvents(), sys.auditEventsSet())

	_, err := s.CreateRecordFileAs(rms.FileLocation{Name: spec}, rms.TextRecords, records,
		rms.ExplicitProfile{Owner: security.SystemUIC, Protection: rms.WholeProtection(objectsProtection)})
	if err == nil {
		_, err = s.Purge(spec, 1)
	}

	if err != nil {
		sys.reportSecurityFile(auditFileName, "written", err)
	}
}
