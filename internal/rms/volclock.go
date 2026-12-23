package rms

import (
	"github.com/tucats/ods2/vmstime"
	"github.com/tucats/ods2/volume"
)

// A file's dates on a volume are the system's time, as VMS's are: the
// creation and revision dates in its header, a rename's revision date,
// the expiration date retention sets, and INITIALIZE's dates. The system's
// time is MountTable.Clock, which a SET TIME, or a test running govax at a
// date of its own, sets apart from the host's. ods2 writes most of these
// dates itself, so each volume rms mounts or initializes is given the
// table's clock (volumeClock); a file's own device then dates whatever
// rms writes on it (volume.Device.Now).

// volumeClock is the table's clock as ods2 takes one, or nil (the host's
// time) when the table has none. It reads t.Clock at each call, so a
// clock the table is given after a volume is mounted is followed too.
func (t *MountTable) volumeClock() volume.Clock {
	if t == nil {
		return nil
	}

	return func() vmstime.VMSTime { return vmstime.VMSTime(t.systemNow()) }
}

// systemNow is the system's time in VMS's format: the table's Clock, else
// the host's. govax's VMS times and ods2's count the same local
// wall-clock ticks from the same day, so one passes for the other as it
// is.
func (t *MountTable) systemNow() uint64 {
	if t != nil && t.Clock != nil {
		return t.Clock()
	}

	return uint64(volume.HostClock())
}

// clockFrom is the clock ods2 takes for a system time given as a function
// in VMS's format, nil (the host's) when there is none.
func clockFrom(now func() uint64) volume.Clock {
	if now == nil {
		return nil
	}

	return func() vmstime.VMSTime { return vmstime.VMSTime(now()) }
}
