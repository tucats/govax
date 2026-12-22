package corevms

import (
	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/vmsdef"
)

// SET MAGTAPE's side here (docs/planning/PHASE-202 - image and
// incremental backup.md, subtask 20; testdata/mag202).
//
// VMS's SET MAGTAPE is a program: it assigns a channel to the tape drive
// and issues the magtape driver's logical functions, IO$_SKIPFILE,
// IO$_SKIPRECORD, IO$_WRITEOF, IO$_REWIND, IO$_UNLOAD, and IO$_SETMODE.
// govax's SET MAGTAPE is Go code (internal/dclcmd's setmagtape.go), so
// it comes here, where each function goes through the driver's own code
// (tapedriver.go): the same gate (who may issue a logical function, and
// whether the drive holds a valid volume), the same tape unit, the same
// statuses, and the same counts, one operation completed on the device
// and one direct I/O of the process for each function, as VMS 7.1's
// device counted them (mag202's D01 and U01).

// MagtapeFunction is one of SET MAGTAPE's driver functions.
type MagtapeFunction int

const (
	// MagtapeSetMode is IO$_SETMODE: /DENSITY, /[NO]LOGSOFT, and
	// /MEDIA_FORMAT. A TU81 takes any density and reports GCR 6250
	// afterwards (rms.TapeDensity), as VMS 7.1's did after
	// /DENSITY=1600 and /DENSITY=800 (mag202's D01).
	MagtapeSetMode MagtapeFunction = iota

	// MagtapeSkipFiles is IO$_SKIPFILE, MagtapeSkipRecords
	// IO$_SKIPRECORD: the count in a word, as the driver reads P1.
	MagtapeSkipFiles
	MagtapeSkipRecords

	// MagtapeWriteMark is IO$_WRITEOF.
	MagtapeWriteMark

	// MagtapeRewind is IO$_REWIND, MagtapeUnload IO$_UNLOAD.
	MagtapeRewind
	MagtapeUnload
)

// The statuses SET MAGTAPE's checks give: CLI's IVDEVTYPE for a device
// that isn't a tape drive and DEVNOTFOR for a tape not mounted foreign,
// as VMS 7.1 gave them (mag202's X01 and X02).
var (
	cliIvDevType = vmsdef.LibrarySymbols["CLI$_IVDEVTYPE"]
	cliDevNotFor = vmsdef.LibrarySymbols["CLI$_DEVNOTFOR"]
)

// MagtapeDevice is the tape drive device names (a device or a logical
// name for one), for SET MAGTAPE: its physical name, or the status that
// refuses it, in the order VMS 7.1 refused them (mag202's X01 and X02):
//
//   - a name that is no device the system has: SS$_NOSUCHDEV (MUA9:,
//     NOSUCH:), or the translation's own failure;
//   - a device that isn't a tape drive: CLI$_IVDEVTYPE (SYS$SYSDEVICE:);
//   - a drive with no volume mounted, a reel in it or not:
//     SS$_DEVNOTMOUNT;
//   - a tape mounted with labels: CLI$_DEVNOTFOR;
//   - a drive a process of another job has allocated, which $ASSIGN
//     would refuse: SS$_DEVALLOC, unless the caller has SHARE
//     (unconfirmed: the probe had one user).
func (env *Environment) MagtapeDevice(device string) (string, uint32) {
	physical, st := env.deviceName(device)
	if st != 0 {
		return "", st
	}

	d, found := env.Devices.Find(physical)
	if !found {
		return "", ssNoSuchDev
	}

	if d.DevClass != iodev.DeviceClassTape {
		return "", cliIvDevType
	}

	if env.Mounts == nil {
		return "", ssDevNotMnt
	}

	m, mounted := env.Mounts.TapeMounted(d.Name)

	switch {
	case !mounted:
		return "", ssDevNotMnt
	case !m.Foreign:
		return "", cliDevNotFor
	case d.Allocated() && !env.InTreeOf(d.PID) && !env.MayShareDevice():
		return "", ssDevAlloc
	}

	return d.Name, 0
}

// Magtape issues fn to the tape drive physical (MagtapeDevice's name), as
// a $QIO on a channel to it would: count is a skip's count, and
// retension sets IO$M_RETENSION on a rewind or an unload, which a TU81
// can't do (SS$_ILLIOFUNC, the tape left where it was: testdata/drv198's
// N01). The status is the function's completion status, or the refusal
// a $QIO would have returned in R0 (SS$_NOPRIV), which completes nothing
// and counts nothing.
func (env *Environment) Magtape(physical string, fn MagtapeFunction, count int, retension bool) uint32 {
	d, found := env.Devices.Find(physical)
	if !found {
		return ssNoSuchDev
	}

	req := &ioRequest{
		channel: &channel{Name: d.Name, Class: d.DevClass, Device: d},
		owner:   env,
		p:       [6]uint32{uint32(int32(count))},
	}

	if retension {
		req.modifiers = ioModRetension
	}

	var (
		done   ioStatus
		reject uint32
	)

	switch fn {
	case MagtapeSetMode:
		done, reject = env.magtapeSetMode(req)
	case MagtapeSkipFiles:
		done, reject = tapeSkipFile(env, req)
	case MagtapeSkipRecords:
		done, reject = tapeSkipRecord(env, req)
	case MagtapeWriteMark:
		done, reject = tapeWriteMark(env, req)
	case MagtapeRewind:
		done, reject = tapeRewind(env, req)
	case MagtapeUnload:
		done, reject = tapeUnload(env, req)
	}

	if reject != 0 {
		return reject
	}

	d.OpCnt++
	env.countIO(true)

	return done.status
}

// magtapeSetMode is IO$_SETMODE as SET MAGTAPE issues it: the drive's
// characteristics set again, with whatever change the qualifier made,
// which on a TU81 only reports the density as GCR 6250 (tapeSet; the
// buffer a program would give is SET's own).
func (env *Environment) magtapeSetMode(req *ioRequest) (ioStatus, uint32) {
	unit, done, reject := env.tapeUnit(req, tapeLogical, tapeReads)
	if unit == nil {
		return done, reject
	}

	unit.SetCharacteristics()

	return env.tapeDone(req, unit, ssNormal, 0), 0
}

// MagtapeAtBOT reports whether the tape drive physical's tape is at the
// beginning of the tape, as its last operation left it: a skip backward
// that ran into BOT leaves it there.
func (env *Environment) MagtapeAtBOT(physical string) bool {
	if env.Mounts == nil {
		return false
	}

	return env.Mounts.TapeUnit(physical).State().BOT
}
