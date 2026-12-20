package corevms

import (
	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/security"
)

// What a $QIO asks of its device's profile (docs/planning/PHASE-192 -
// device security.md, Decision 6). The drivers' function tables
// (qio.go's ioDrivers) say what each function does; this table says what
// access it needs, so that every check is made in one place, at $QIO's
// step 4, through deviceAccess (devaccess.go), and a refusal is $QIO's
// R0, SS$_NOPRIV, the request never queued.
//
// VMS 7.1 checked each $QIO, not the channel's assignment: a channel
// TESTER assigned to a terminal at (W:R) could read and not write, and
// one to a mailbox closed to it could be assigned and neither read nor
// written (testdata/dev192's C01 and C02). A function this table doesn't
// list (sense mode, set mode) asks the profile nothing; the drivers
// check what privileges those need (ruleTerminalSetChar,
// ruleMailboxSetProt).

// qioAccessNeeded is, for each device class whose profile a $QIO asks,
// the access each function needs.
var qioAccessNeeded = map[iodev.DeviceClass]map[uint32]security.Access{
	iodev.DeviceClassTT: {
		ioCode("IO$_READVBLK"):    security.Read,
		ioCode("IO$_READLBLK"):    security.Read,
		ioCode("IO$_TTYREADALL"):  security.Read,
		ioCode("IO$_TTYREADPALL"): security.Read,
		ioCode("IO$_READPROMPT"):  security.Read,
		ioCode("IO$_WRITEVBLK"):   security.Write,
		ioCode("IO$_WRITELBLK"):   security.Write,
	},

	// A mailbox's physical functions are its virtual ones, so they ask
	// the same (unconfirmed: C02 tried virtual and logical).
	iodev.DeviceClassMailbox: {
		ioCode("IO$_READVBLK"):  security.Read,
		ioCode("IO$_READLBLK"):  security.Read,
		ioCode("IO$_READPBLK"):  security.Read,
		ioCode("IO$_WRITEVBLK"): security.Write,
		ioCode("IO$_WRITELBLK"): security.Write,
		ioCode("IO$_WRITEPBLK"): security.Write,
		ioCode("IO$_WRITEOF"):   security.Write,
	},

	// A tape's reads ask R and its writes W, whatever their kind, as a
	// mailbox's do (docs/planning/PHASE-198 - magtape driver.md, subtask
	// 6); its other functions ask the profile nothing here. The
	// privileges its logical and physical functions need are its
	// driver's (tapedriver.go's tapeUnit), which asks L access of a
	// process without LOG_IO on a tape mounted foreign
	// (testdata/drv198's X02). P access gave nothing without PHY_IO
	// (X02); what an erase asks is unconfirmed.
	iodev.DeviceClassTape: {
		ioCode("IO$_READVBLK"):  security.Read,
		ioCode("IO$_READLBLK"):  security.Read,
		ioCode("IO$_READPBLK"):  security.Read,
		ioCode("IO$_WRITEVBLK"): security.Write,
		ioCode("IO$_WRITELBLK"): security.Write,
		ioCode("IO$_WRITEPBLK"): security.Write,
		ioCode("IO$_WRITEOF"):   security.Write,
	},
}

// qioPrivileged is, for each device class, the functions that need a
// privilege whatever the profile: a terminal's physical reads and
// writes, refused to TESTER at (W:RWPL) (C01). *Unconfirmed:* whether a
// process with PHY_IO also needs P access by the profile; govax asks
// nothing more, as a disk's block I/O asks nothing of its L and P bits
// (D01). A disk's block I/O has its own rules in its driver
// (disklogical.go).
var qioPrivileged = map[iodev.DeviceClass]map[uint32]*PrivilegeRule{
	iodev.DeviceClassTT: {
		ioCode("IO$_READPBLK"):  ruleTerminalPhysical,
		ioCode("IO$_WRITEPBLK"): ruleTerminalPhysical,
	},
}

// qioAccess is the status of $QIO's check of function on device d: 0 if
// the process may perform it, else SS$_NOPRIV. The null device asks
// nothing: every process may read and write it.
func (env *Environment) qioAccess(d *iodev.Device, function uint32) uint32 {
	if d.DevType == iodev.DeviceTypeNull {
		return 0
	}

	if r, ok := qioPrivileged[d.DevClass][function]; ok {
		return env.requirePrivilege(r)
	}

	want, ok := qioAccessNeeded[d.DevClass][function]
	if !ok {
		return 0
	}

	o := deviceObject{env: env, name: d.Name}
	if !env.deviceAccess(d.Name, o.Profile(), eventQIO, want) {
		return ssNoPriv
	}

	// A mailbox's read or write asks LOGICAL access too, as VMS 7.1's
	// alarms named it after the READ or WRITE (testdata/dev192's H03).
	if d.DevClass == iodev.DeviceClassMailbox {
		env.observeDevice(d, security.Logical)
	}

	return 0
}
