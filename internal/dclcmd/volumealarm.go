package dclcmd

import (
	"strings"

	"github.com/tucats/govax/internal/corevms"
)

// The alarms of a volume mounted and dismounted (docs/planning/PHASE-192
// - device security.md, Decision 9): raised by corevms's
// RaiseVolumeAlarm while SET AUDIT/ALARM's MOUNT event is enabled, as
// VMS 7.1 raised them (testdata/dev192's H06).

// mountFlags are a MOUNT's qualifiers as the alarm's "Mount flags:"
// writes them: VMS 7.1 gave "/NOASSIST/MESSAGE/SYSTEM" for MOUNT/SYSTEM
// /NOASSIST (/MESSAGE the default). The others' names and places, in
// the same order by name, are unconfirmed.
func mountFlags(q MountQualifiers) string {
	var flags []string

	add := func(on bool, flag string) {
		if on {
			flags = append(flags, flag)
		}
	}

	add(!q.Assist, "/NOASSIST")
	add(q.Group, "/GROUP")
	add(q.Message, "/MESSAGE")

	if len(q.Override) > 0 {
		flags = append(flags, "/OVERRIDE=("+strings.Join(q.Override, ",")+")")
	}

	add(q.NoQuota, "/NOQUOTA")
	add(q.Share, "/SHARE")
	add(q.System, "/SYSTEM")
	add(!q.Write, "/NOWRITE")

	return strings.Join(flags, "")
}

// dismountFlags are a DISMOUNT's qualifiers as the alarm's "Dismount
// flags:" writes them: VMS 7.1 gave "/NOUNLOAD" for DISMOUNT/NOUNLOAD;
// /ABORT's, and "/UNLOAD" for VMS's default, are unconfirmed.
func dismountFlags(abort, noUnload bool) string {
	flags := "/UNLOAD"
	if noUnload {
		flags = "/NOUNLOAD"
	}

	if abort {
		flags = "/ABORT" + flags
	}

	return flags
}

// mountedVolumeOn is what a volume's alarm names of the volume mounted
// on physical, read while it is mounted: its label, owner, and
// protection, its device's full name, and the logical name MOUNT gave
// it; false if nothing is mounted there or there is no process.
func (c *Context) mountedVolumeOn(physical string) (corevms.VolumeAlarm, bool) {
	if c.RTL == nil || c.Mounts == nil {
		return corevms.VolumeAlarm{}, false
	}

	bare := strings.TrimSuffix(strings.TrimPrefix(physical, "_"), ":")

	label, ok := c.Mounts.VolumeLabel(bare)
	if !ok {
		return corevms.VolumeAlarm{}, false
	}

	v := corevms.VolumeAlarm{
		Label:  strings.TrimSpace(label),
		Device: "_" + c.RTL.NodeName + "$" + bare + ":",
	}

	if _, owner, protection, err := c.RTL.Session.VolumeProfile(bare + ":"); err == nil {
		v.Owner, v.Protection = uint32(owner), uint16(protection)
	}

	v.LogicalName, _ = c.volumeLogicalName(bare)

	return v, true
}

// raiseMountAlarm raises the alarm of the volume just mounted on
// physical by a MOUNT with qualifiers q.
func (c *Context) raiseMountAlarm(physical string, q MountQualifiers) {
	if v, ok := c.mountedVolumeOn(physical); ok {
		v.Flags = mountFlags(q)
		c.RTL.RaiseVolumeAlarm(false, v)
	}
}
