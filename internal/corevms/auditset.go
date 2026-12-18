package corevms

import (
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/vmserrors"
)

// SET AUDIT and SHOW AUDIT, the services DCL's commands call
// (dclcmd/audit.go), and the alarm SET AUDIT raises (audit.go has the
// events).

// alarmEvents are the events enabled for alarms, as shipped until set.
func (sys *System) alarmEvents() *auditEvents {
	if sys.alarms == nil {
		sys.alarms = shippedAuditEvents()
	}

	return sys.alarms
}

// auditEventsSet are the events enabled for audits, as shipped until
// set.
func (sys *System) auditEventsSet() *auditEvents {
	if sys.audits == nil {
		sys.audits = shippedAuditEvents()
	}

	return sys.audits
}

// AuditChange is a SET AUDIT: whether it sets alarms, audits, or both,
// /CLASS's class ("" for FILE), and /ENABLE's and /DISABLE's keywords,
// each with its value ("ACCESS=(FAILURE:READ)").
type AuditChange struct {
	Alarm, Audit    bool
	Class           string
	Enable, Disable []string
	HasEnable       bool
	HasDisable      bool
}

// SetAudit is SET AUDIT: the process needs SECURITY (SS$_NOSECURITY, as
// VMS 7.1 refused TESTER: H07). /ENABLE is applied first and /DISABLE
// last, as the DCL Dictionary says, each raising its own alarm (H08):
// "Security alarm state set" (and "Security audit state set" for
// /AUDIT, unconfirmed). A keyword or class it doesn't know is
// %CLI-W-IVKEYW, and nothing changes. The settings are kept on the
// system volume (auditfile.go).
func (env *Environment) SetAudit(c AuditChange) error {
	if st := env.requirePrivilege(ruleAudit); st != 0 {
		return vmserrors.New(st)
	}

	class := "FILE"
	if c.Class != "" {
		class = matchKeyword(c.Class, auditClasses)
		if class == "" {
			return badKeyword(c.Class)
		}
	}

	sys := env.System

	type step struct {
		items []string
		on    bool
	}

	var steps []step
	if c.HasEnable {
		steps = append(steps, step{c.Enable, true})
	}

	if c.HasDisable {
		steps = append(steps, step{c.Disable, false})
	}

	// Every keyword checked before anything changes.
	for _, s := range steps {
		if err := newAuditEvents().apply(s.items, class, s.on); err != nil {
			return err
		}
	}

	for _, s := range steps {
		if c.Alarm {
			_ = sys.alarmEvents().apply(s.items, class, s.on)
			env.stateSetAlarm("Security alarm state set", "Alarm flags", sys.alarmEvents(), class, s.items)
		}

		if c.Audit {
			_ = sys.auditEventsSet().apply(s.items, class, s.on)
			env.stateSetAlarm("Security audit state set", "Audit flags", sys.auditEventsSet(), class, s.items)
		}
	}

	if len(steps) > 0 {
		sys.saveAuditSettings()
	}

	return nil
}

// classItems reports whether items name a class's events (ACCESS,
// CREATE, DEACCESS, DELETE) rather than the system's.
func classItems(items []string) bool {
	for _, item := range items {
		name, _, _ := cutKeyword(item)

		switch matchKeyword(strings.TrimSpace(name), auditKeywords) {
		case "ACCESS", "CREATE", "DEACCESS", "DELETE":
			return true
		}
	}

	return false
}

// stateSetAlarm is SET AUDIT's own alarm, which can't be disabled: an
// OPCOM message of the SECURITY class from AUDIT$SERVER, as VMS 7.1 sent
// it (H07, H08, H02): the event, the time, the process's PID and
// username, then the flags now enabled, or for a class's events the
// class and its events now enabled.
//
//	Message from user AUDIT$SERVER on SIMVAX
//	Security alarm (SECURITY) and security audit (SECURITY) on SIMVAX, system id: 1074
//	Auditable event:          Security alarm state set
//	Event time:               18-DEC-2026 06:15:36.11
//	PID:                      0000010F
//	Username:                 SYSTEM
//	Alarm flags:              ACL,MOUNT,AUTHORIZATION
//	                          BREAKIN: (DIALUP,LOCAL,REMOTE,NETWORK,DETACHED)
func (env *Environment) stateSetAlarm(event, flagsLabel string, events *auditEvents, class string, items []string) {
	lines := env.alarmHead(event, true)

	flags := events.flagLines()

	if classItems(items) {
		lines = append(lines, alarmField("Object class name", class))
		flags = events.classFlagLines(class)
	}

	for i, l := range flags {
		label := ""
		if i == 0 {
			label = flagsLabel
		}

		lines = append(lines, alarmField(label, l))
	}

	env.opcomSend(opcClassSecurity, nil, lines...)
}

// alarmField is an alarm's line: its label and colon in 26 columns, then
// the value; a line with no label continues the one before.
func alarmField(label, value string) string {
	if label == "" {
		return strings.Repeat(" ", 26) + value
	}

	return fmt.Sprintf("%-26s%s", label+":", value)
}

// alarmHead is the lines an alarm of env's begins with: AUDIT$SERVER's
// message, the event, its time, and the process's PID and username,
// each padded to 15 columns as VMS 7.1 padded them. alsoAudit says the
// event is an audit too ("Security alarm (SECURITY) and security audit
// (SECURITY)"), as SET AUDIT's own always is. The system id is 0: govax
// has no SCSSYSTEMID.
func (env *Environment) alarmHead(event string, alsoAudit bool) []string {
	stamp, _ := formatVMSTime(env.Clock(), false)
	node := env.NodeName

	kind := "Security alarm (SECURITY)"
	if alsoAudit {
		kind += " and security audit (SECURITY)"
	}

	return []string{
		"Message from user AUDIT$SERVER on " + node,
		fmt.Sprintf("%s on %s, system id: 0", kind, node),
		alarmField("Auditable event", event),
		alarmField("Event time", stamp),
		alarmField("PID", fmt.Sprintf("%-15s", fmt.Sprintf("%08X", env.Process.PID))),
		alarmField("Username", fmt.Sprintf("%-15s", strings.TrimSpace(env.Process.Username))),
	}
}

// ShowAudit is SHOW AUDIT's lines: with alarms, the events enabled for
// alarms; with audits, those for audits; with all, VMS 7.1's journal,
// server, and archiving sections first (S00), govax having neither
// journal nor server (unconfirmed: the values are VMS's as shipped).
// Neither alarms nor audits is both, a blank line between (H01). It
// needs SECURITY (H07).
func (env *Environment) ShowAudit(alarms, audits, all bool) ([]string, error) {
	if st := env.requirePrivilege(ruleAudit); st != 0 {
		return nil, vmserrors.New(st)
	}

	var lines []string

	if all {
		lines = append(lines, auditServerLines...)
		alarms, audits = true, true
	}

	both := !alarms && !audits
	if both {
		alarms, audits = true, true
	}

	if alarms {
		lines = append(lines, "System security alarms currently enabled for:")
		lines = append(lines, env.System.alarmEvents().showLines()...)
	}

	if audits {
		if both {
			lines = append(lines, "")
		}

		lines = append(lines, "System security audits currently enabled for:")
		lines = append(lines, env.System.auditEventsSet().showLines()...)
	}

	return lines, nil
}

// auditServerLines are SHOW AUDIT/ALL's sections before the events, as
// VMS 7.1 showed them (S00).
var auditServerLines = []string{
	"List of audit journals:",
	"  Journal name:           SECURITY",
	"  Journal owner:          (system audit journal)",
	"  Destination:            SYS$COMMON:[SYSMGR]SECURITY.AUDIT$JOURNAL",
	"  Monitoring:             enabled",
	"    Warning thresholds,   Block count:    100     Duration:    2 00:00:00.0",
	"    Action thresholds,    Block count:     25     Duration:    0 00:30:00.0",
	"Security auditing server characteristics:",
	"  Database version:       4.4",
	"  Backlog (total):        100, 200, 300",
	"  Backlog (process):      5, 2",
	"  Server processing intervals:",
	"    Archive flush:        0 00:01:00.00",
	"    Journal flush:        0 00:05:00.00",
	"    Resource scan:        0 00:05:00.00",
	"  Final resource action:  purge oldest audit events",
	"Security archiving information:",
	"  Archiving events:       none",
	"  Archive destination:    ",
}
