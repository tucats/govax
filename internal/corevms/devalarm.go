package corevms

import (
	"fmt"
	"strings"

	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/govax/internal/vmserrors"
)

// Device alarms (docs/planning/PHASE-192 - device security.md, Decision
// 9): an access to a device that SET AUDIT/ALARM's ACCESS events for the
// DEVICE class, or an alarm ACE on the device's ACL with the ACL event
// enabled, asks to be told of; a mailbox made or deleted, by CREATE and
// DELETE; a volume mounted or dismounted, by MOUNT. Each is an OPCOM
// message of the SECURITY class from AUDIT$SERVER, in the form VMS 7.1
// gave (testdata/dev192's H02 to H06):
//
//	Message from user AUDIT$SERVER on SIMVAX
//	Security alarm (SECURITY) on SIMVAX, system id: 1074
//	Auditable event:          Object access
//	Event information:        channel assignment request ($ASSIGN)
//	Event time:               18-DEC-2026 06:13:55.48
//	PID:                      00000126
//	Process name:             BATCH_22
//	Username:                 TESTER
//	Process owner:            [PROT93,TESTER]
//	Image name:               SIMVAX$DUA0:[TESTER]DV192.EXE;1
//	Object class name:        DEVICE
//	Object name:              _SIMVAX$TTA1:
//	Object owner:             [SYSTEM]
//	Object protection:        SYSTEM:RWPL, OWNER:RWPL, GROUP:, WORLD:
//	Access requested:         READ
//	Status:                   %SYSTEM-F-NOPRIV, insufficient privilege or object protection violation

// eventInformation is the "Event information:" line of an access alarm
// raised by each kind of request: VMS 7.1 gave one for $ASSIGN, $ALLOC,
// and $GET_SECURITY, and none for a $QIO (H02 to H04); $SET_SECURITY's
// is govax's guess, by the others' pattern (unconfirmed).
var eventInformation = map[deviceEvent]string{
	eventAssign:      "channel assignment request ($ASSIGN)",
	eventAlloc:       "device allocation request ($ALLOC)",
	eventGetSecurity: "object security profile display request ($GET_SECURITY)",
	eventSetSecurity: "object security profile modification request ($SET_SECURITY)",
}

// deviceAccessNames are a device's kinds of access, in the order an
// alarm's "Access requested:" lists them (VMS 7.1: "READ,WRITE").
var deviceAccessNames = []struct {
	access security.Access
	name   string
}{
	{security.Read, "READ"},
	{security.Write, "WRITE"},
	{security.Physical, "PHYSICAL"},
	{security.Logical, "LOGICAL"},
	{security.Control, "CONTROL"},
}

// deviceAccessList is access as an alarm lists it: "READ,WRITE".
func deviceAccessList(access security.Access) []string {
	var names []string

	for _, a := range deviceAccessNames {
		if access&a.access != 0 {
			names = append(names, a.name)
		}
	}

	return names
}

// accessCheck is the outcome of a check of a device's profile, for its
// alarm: whether it was granted, the access the alarm names, and the
// conditions it meets (SUCCESS or FAILURE, and the privilege that gave
// it, if one did).
type accessCheck struct {
	granted    bool
	access     security.Access
	conditions []string
}

// checkDevice asks p for each of wants in turn, as deviceAccess does, and
// says what an alarm would report. Granted, the access named is what was
// granted of wants, CONTROL left out when anything else was (VMS 7.1's
// $ASSIGN named "READ,WRITE": H03); refused, the first of wants (its
// "READ": H02).
func checkDevice(c security.Credentials, p security.Profile, wants ...security.Access) accessCheck {
	var (
		granted security.Access
		sources security.Source
	)

	for _, w := range wants {
		if d := security.Check(c, p, w); d.Granted {
			granted |= w
			sources |= d.Sources
		}
	}

	if granted == 0 {
		var first security.Access
		if len(wants) > 0 {
			first = wants[0]
		}

		return accessCheck{access: first, conditions: []string{"FAILURE"}}
	}

	if granted&^security.Control != 0 {
		granted &^= security.Control
	}

	return accessCheck{granted: true, access: granted, conditions: append([]string{"SUCCESS"}, privilegeConditions(c, sources)...)}
}

// privilegeConditions are the ACCESS conditions of a privilege that gave
// an access: BYPASS and READALL by their sources, SYSPRV and GRPPRV when
// the system category gave it to a process outside the system group
// (unconfirmed: the probe granted nothing by a privilege).
func privilegeConditions(c security.Credentials, sources security.Source) []string {
	var conds []string

	if sources&security.FromBYPASS != 0 {
		conds = append(conds, "BYPASS")
	}

	if sources&security.FromREADALL != 0 {
		conds = append(conds, "READALL")
	}

	if sources&security.FromSystem != 0 && !c.InSystemGroup() {
		switch {
		case c.Has(security.PrivSYSPRV):
			conds = append(conds, "SYSPRV")
		case c.Has(security.PrivGRPPRV):
			conds = append(conds, "GRPPRV")
		}
	}

	return conds
}

// wantsAlarm reports whether the alarm settings for class (DEVICE,
// VOLUME), or an alarm ACE on p's ACL with ACL alarms enabled, ask for an
// alarm of check.
func (sys *System) wantsAlarm(class string, p security.Profile, check accessCheck) bool {
	alarms := sys.alarmEvents()

	for _, cond := range check.conditions {
		for _, a := range deviceAccessList(check.access) {
			if alarms.Access(class, cond, a) {
				return true
			}
		}
	}

	if !alarms.Flag("ACL") {
		return false
	}

	// An alarm ACE names the accesses it watches and whether success,
	// failure, or both (the Guide to System Security, 6.2.2); VMS 7.1
	// raised one for READ and WRITE, not for the LOGICAL a mailbox's
	// write asks too (H04).
	want := security.AlarmFailure
	if check.granted {
		want = security.AlarmSuccess
	}

	for _, ace := range p.ACL {
		if ace.Type == security.TypeAlarm && ace.Flags&want != 0 && ace.Access&check.access != 0 {
			return true
		}
	}

	return false
}

// raiseAccessAlarm sends check's alarm, if one is wanted, for the device
// whose full name is object.
func (env *Environment) raiseAccessAlarm(object string, p security.Profile, event deviceEvent, check accessCheck) {
	env.raiseClassAlarm("DEVICE", security.DeviceLetters, object, p, event, check)
}

// raiseClassAlarm is raiseAccessAlarm for an object of class (DEVICE,
// VOLUME), whose protection's letters are letters (RWPL, RWCD).
func (env *Environment) raiseClassAlarm(class, letters, object string, p security.Profile, event deviceEvent, check accessCheck) {
	sys := env.System
	if sys == nil || sys.alarming || !sys.wantsAlarm(class, p, check) {
		return
	}

	lines := env.objectAlarmHead("Object access", eventInformation[event])
	lines = append(lines, alarmField("Object class name", class), alarmField("Object name", object))

	status := uint32(ssNormal)
	if !check.granted {
		status = ssNoPriv
		lines = append(lines,
			alarmField("Object owner", env.OwnerText(uint32(p.Owner))),
			alarmField("Object protection", protectionText(p.Protection, letters)))
	}

	lines = append(lines,
		alarmField("Access requested", strings.Join(deviceAccessList(check.access), ",")),
		alarmField("Status", statusText(status)))

	env.sendAlarm(lines)
}

// sendAlarm sends an alarm's lines to the security operators. An alarm
// raised while one is being sent (an operator's terminal written by a
// check that wants one) is dropped, so that alarms can't feed
// themselves.
func (env *Environment) sendAlarm(lines []string) {
	sys := env.System

	sys.alarming = true
	defer func() { sys.alarming = false }()

	env.opcomSend(opcClassSecurity, nil, lines...)
}

// objectAlarmHead is the lines an alarm of an object's event begins with
// (H02 to H06): AUDIT$SERVER's message, the event and its information
// ("" for none), the time, and who: the PID, process name, and username
// in 16 columns each, the process's owner, its terminal if it is
// interactive, and the image it runs, if one.
func (env *Environment) objectAlarmHead(event, information string) []string {
	stamp, _ := formatVMSTime(env.Clock(), false)
	node := env.NodeName
	p := env.Process

	lines := []string{
		"Message from user AUDIT$SERVER on " + node,
		fmt.Sprintf("Security alarm (SECURITY) on %s, system id: 0", node),
		alarmField("Auditable event", event),
	}

	if information != "" {
		lines = append(lines, alarmField("Event information", information))
	}

	lines = append(lines,
		alarmField("Event time", stamp),
		alarmField("PID", fmt.Sprintf("%-16s", fmt.Sprintf("%08X", p.PID))),
		alarmField("Process name", fmt.Sprintf("%-16s", p.Name)),
		alarmField("Username", fmt.Sprintf("%-16s", strings.TrimSpace(p.Username))),
		alarmField("Process owner", env.OwnerText(p.UIC)))

	if env.jobMode() == jpiInteractive && p.Terminal != "" {
		lines = append(lines, alarmField("Terminal name", strings.TrimPrefix(p.Terminal, "_")))
	}

	if p.ImageName != "" {
		lines = append(lines, alarmField("Image name", p.ImageName))
	}

	return lines
}

// protectionText is a protection mask as an alarm's "Object protection:"
// writes it, each category's letters of the four given ("RWPL" for a
// device, "RWCD" for a volume): "SYSTEM:RWPL, OWNER:RWPL, GROUP:, WORLD:"
// (H02, H06). A set bit in the mask denies.
func protectionText(mask security.Protection, letters string) string {
	categories := []string{"SYSTEM", "OWNER", "GROUP", "WORLD"}
	parts := make([]string, len(categories))

	for i, name := range categories {
		denied := uint16(mask) >> (4 * uint(i)) & 0xF
		text := name + ":"

		for bit := range 4 {
			if denied&(1<<uint(bit)) == 0 {
				text += letters[bit : bit+1]
			}
		}

		parts[i] = text
	}

	return strings.Join(parts, ", ")
}

// statusText is a status's message as an alarm's "Status:" gives it:
// "%SYSTEM-S-NORMAL, normal successful completion".
func statusText(status uint32) string {
	return "%" + vmserrors.New(status).Error()
}

// observeDevice raises the alarm of an access that a privilege, not the
// profile, decides, as the profile would have reported it: a disk's
// block read (READ) or write (WRITE), and the LOGICAL access a mailbox's
// read and write ask after their READ or WRITE (VMS 7.1: H03's alarms).
// Only an access the profile grants is reported; one it doesn't is
// neither refused nor reported (unconfirmed).
func (env *Environment) observeDevice(d *iodev.Device, access security.Access) {
	o := deviceObject{env: env, name: d.Name}
	p := o.Profile()

	check := checkDevice(env.Credentials(), p, access)
	if check.granted {
		env.raiseAccessAlarm(nodeDeviceName(env, d), p, eventQIO, check)
	}
}

// mailboxEventAlarm raises the alarm of a mailbox made ("Object
// creation", by CREATE) or deleted ("Object deletion", by DELETE, which
// VMS 7.1 named "Access requested: LOGICAL"): H05. VMS 7.1 raised them
// for its SET AUDIT image's own temporary mailboxes as well as for a
// permanent one.
func (env *Environment) mailboxEventAlarm(d *iodev.Device, deleted bool) {
	sys := env.System
	if sys == nil || sys.alarming {
		return
	}

	event, other := "Object creation", "CREATE"
	if deleted {
		event, other = "Object deletion", "DELETE"
	}

	if !sys.alarmEvents().Other("DEVICE", other) {
		return
	}

	lines := env.objectAlarmHead(event, "")
	lines = append(lines, alarmField("Object class name", "DEVICE"), alarmField("Object name", nodeDeviceName(env, d)))

	if deleted {
		lines = append(lines, alarmField("Access requested", "LOGICAL"))
	}

	lines = append(lines, alarmField("Status", statusText(ssNormal)))
	env.sendAlarm(lines)
}

// VolumeAlarm is what a volume's mount or dismount alarm names: the
// volume's label, owner, and protection, the device (its full name), the
// logical name a dismount names, and the command's flags as VMS writes
// them ("/NOASSIST/MESSAGE/SYSTEM").
type VolumeAlarm struct {
	Label       string
	Device      string
	Owner       uint32
	Protection  uint16
	LogicalName string
	Flags       string
}

// RaiseVolumeAlarm raises the alarm of a volume mounted ("Volume
// mount") or dismounted ("Volume dismount") while MOUNT alarms are
// enabled, in VMS 7.1's form (H06): of the VOLUME class, a mount naming
// the volume's owner and protection and the device without its
// underscore, a dismount the device with it and the volume's logical
// name; the label in 16 columns, the device in 64.
func (env *Environment) RaiseVolumeAlarm(dismount bool, v VolumeAlarm) {
	sys := env.System
	if sys == nil || sys.alarming || !sys.alarmEvents().Flag("MOUNT") {
		return
	}

	event := "Volume mount"
	if dismount {
		event = "Volume dismount"
	}

	device := "_" + strings.TrimPrefix(v.Device, "_")

	lines := env.objectAlarmHead(event, "")
	lines = append(lines, alarmField("Object class name", "VOLUME"))

	if !dismount {
		device = device[1:]
		lines = append(lines,
			alarmField("Object owner", env.OwnerText(v.Owner)),
			alarmField("Object protection", protectionText(security.Protection(v.Protection), "RWCD")))
	}

	lines = append(lines,
		alarmField("Volume name", fmt.Sprintf("%-16s", v.Label)),
		alarmField("Device name", fmt.Sprintf("%-64s", device)))

	if dismount {
		if v.LogicalName != "" {
			lines = append(lines, alarmField("Logical name", v.LogicalName))
		}

		lines = append(lines, alarmField("Dismount flags", v.Flags))
	} else {
		lines = append(lines, alarmField("Mount flags", v.Flags))
	}

	env.sendAlarm(lines)
}
