package corevms

import (
	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vm"
	"github.com/tucats/govax/internal/vmsdef"
)

// The magtape driver (docs/planning/PHASE-198 - magtape driver.md,
// Decision 2): $QIO to a tape drive, MUA0: to MUA3:.
//
// # How a program uses a tape
//
// A tape is read and written a block at a time, in order. Each
// IO$_WRITELBLK puts one block (a record, 14 to 65,535 bytes) at the
// tape's position and moves past it; IO$_WRITEOF puts a tape mark there,
// which is how files are separated on a tape. Each IO$_READLBLK reads
// the next block into the program's buffer, or reports the tape mark it
// met instead (SS$_ENDOFFILE). With the IO$M_REVERSE modifier a read
// goes backward. Other functions skip blocks or files, rewind the tape,
// unload it, and sense or set its characteristics; nothing is ever
// addressed by a block number, as a disk's blocks are (the p3 a disk
// takes is ignored).
//
// The functions come in three kinds, by who may issue them (the I/O
// User's Reference Manual, 3.3):
//
//   - logical functions (READLBLK, WRITELBLK, WRITEOF, the skips, rewind,
//     unload, sense and set mode) need LOG_IO or PHY_IO, unless the tape
//     is mounted foreign, when any process that may use the drive may
//     issue them; either way, the tape must be mounted (SS$_DEVNOTMOUNT);
//   - physical functions (READPBLK, WRITEPBLK, sense and set
//     characteristics, PACKACK, AVAILABLE, DSE) need PHY_IO, and work
//     on a reel that isn't mounted, once PACKACK has made it valid
//     (SS$_VOLINV before, SS$_MEDOFL with no reel);
//   - virtual functions (READVBLK, WRITEVBLK) are logical ones on a tape
//     mounted foreign; on a labeled tape they go through the tape ACP
//     (Phase 199).
//
// # Who does what
//
// The tape itself is rms's (rms.TapeUnit, Decision 1): its position, the
// reel in the drive, what the last operation met. This driver checks a
// request, calls the unit, and turns the unit's outcome into the I/O
// status block: a VMS status, a count, and the device's DEVDEPEND
// characteristics, which it also keeps on the device record after every
// function (updateTapeDevice), where $GETDVI, F$GETDVI, and SHOW DEVICE
// read them. Which statuses VMS's TU81 on simh's TQ gives where the
// manual is silent are the phase doc's Decision 3, unconfirmed until the
// probe testdata/drv198 settles them.

// tapeFunctions is the magtape driver's function table (ioDrivers).
var tapeFunctions = map[uint32]ioFunc{
	ioCode("IO$_READLBLK"):  tapeReadLogical,
	ioCode("IO$_READPBLK"):  tapeReadPhysical,
	ioCode("IO$_READVBLK"):  tapeReadVirtual,
	ioCode("IO$_WRITELBLK"): tapeWriteLogical,
	ioCode("IO$_WRITEPBLK"): tapeWritePhysical,
	ioCode("IO$_WRITEVBLK"): tapeWriteVirtual,
	ioCode("IO$_WRITEOF"):   tapeWriteMark,
}

// The statuses the driver gives that this package names nowhere else.
var (
	ssDataOverrun = vmsdef.Symbols["SS$_DATAOVERUN"]
	ssEndOfTape   = vmsdef.Symbols["SS$_ENDOFTAPE"]
	ssEndOfVolume = vmsdef.Symbols["SS$_ENDOFVOLUME"]
	ssFormat      = vmsdef.Symbols["SS$_FORMAT"]
	ssMedOfl      = vmsdef.Symbols["SS$_MEDOFL"]
	ssParity      = vmsdef.Symbols["SS$_PARITY"]
	ssTapePosLost = vmsdef.Symbols["SS$_TAPEPOSLOST"]
	ssVolInv      = vmsdef.Symbols["SS$_VOLINV"]
	ssWritLckTape = vmsdef.Symbols["SS$_WRITLCK"]
)

// The modifier the driver reads so far.
var (
	ioModReverse = ioCode("IO$M_REVERSE")
)

// tapeAccess is a function's kind, by who may issue it (this file's
// comment).
type tapeAccess int

const (
	tapeLogical tapeAccess = iota
	tapePhysical
	tapeVirtual
)

// tapeUnit is the gate every tape function passes: who may issue it,
// and whether the tape is mounted as it needs. It returns the drive's
// unit, or the request's end: reject for $QIO's R0 (SS$_NOPRIV), or a
// completion status when the function can't go on (SS$_DEVNOTMOUNT).
// writing says the function writes, which a tape mounted /NOWRITE
// refuses (SS$_WRITLCK).
func (env *Environment) tapeUnit(req *ioRequest, access tapeAccess, writing bool) (*rms.TapeUnit, ioStatus, uint32) {
	d := req.channel.Device

	if env.Mounts == nil {
		return nil, ioStatus{status: ssDevNotMnt}, 0
	}

	mount, mounted := env.Mounts.TapeMounted(d.Name)
	foreign := mounted && mount.Foreign

	switch access {
	case tapePhysical:
		if st := env.requirePrivilege(ruleTapePhysical); st != 0 {
			return nil, ioStatus{}, st
		}

	case tapeLogical, tapeVirtual:
		// A foreign tape's logical and virtual functions need no
		// privilege; a virtual one never does (the ACP decides).
		if access == tapeLogical && !foreign {
			if st := env.requirePrivilege(ruleTapeLogical); st != 0 {
				return nil, ioStatus{}, st
			}
		}

		if !mounted {
			return nil, ioStatus{status: ssDevNotMnt}, 0
		}

		if writing && !mount.Writable {
			return nil, ioStatus{status: ssWritLckTape}, 0
		}
	}

	return env.Mounts.TapeUnit(d.Name), ioStatus{}, 0
}

// tapeRefusal is the status of an operation the unit refused, and
// whether it refused it.
func tapeRefusal(o rms.TapeOutcome) (uint32, bool) {
	switch o {
	case rms.TapeNoReel:
		return ssMedOfl, true
	case rms.TapeNotValid:
		return ssVolInv, true
	case rms.TapePositionLost:
		return ssTapePosLost, true
	case rms.TapeWriteLocked:
		return ssWritLckTape, true
	}

	return 0, false
}

// tapeDone completes a request on unit's drive with status and count:
// the device record brought up to date, and DEVDEPEND in the IOSB's
// second longword.
func (env *Environment) tapeDone(req *ioRequest, unit *rms.TapeUnit, status uint32, count int) ioStatus {
	d := req.channel.Device
	updateTapeDevice(d, unit.State())

	return ioStatus{status: status, count: uint16(count), info: d.DevDepend}
}

// tapeReadLogical is IO$_READLBLK, tapeReadPhysical IO$_READPBLK, and
// tapeReadVirtual IO$_READVBLK.
func tapeReadLogical(env *Environment, req *ioRequest) (ioStatus, uint32) {
	return env.tapeRead(req, tapeLogical)
}

func tapeReadPhysical(env *Environment, req *ioRequest) (ioStatus, uint32) {
	return env.tapeRead(req, tapePhysical)
}

func tapeReadVirtual(env *Environment, req *ioRequest) (ioStatus, uint32) {
	return env.tapeRead(req, tapeVirtual)
}

// tapeRead reads the next block into the buffer at p1, p2 bytes long
// (14 to 65,535), forward or, with IO$M_REVERSE, backward.
//
// Forward, the block's first bytes fill the buffer from p1. In reverse
// the drive fills the buffer from its top down, so the block ends at
// p1+p2: "the start of the block is at P1 plus P2 minus the length read"
// (the I/O manual, 3.3.1). A block larger than the buffer is
// SS$_DATAOVERUN with the part that fits (the first part forward, the
// last in reverse) and the block's whole size as the count. A tape mark,
// and a reverse read at BOT, are SS$_ENDOFFILE with a count of 0. At or
// past EOT a read's status is still SS$_NORMAL.
func (env *Environment) tapeRead(req *ioRequest, access tapeAccess) (ioStatus, uint32) {
	unit, done, reject := env.tapeUnit(req, access, false)
	if unit == nil {
		return done, reject
	}

	addr, size := req.p[0], req.p[1]&0xFFFF
	if size < rms.MinTapeBlock {
		return ioStatus{}, ssBadParam
	}

	if !env.accessible(addr, size, vm.AccessWrite) {
		return ioStatus{}, ssAccVio
	}

	reverse := req.modified(ioModReverse)

	r, err := unit.Read(reverse, int(size))
	if err != nil {
		return env.tapeDone(req, unit, ssParity, 0), 0
	}

	if st, refused := tapeRefusal(r.Outcome); refused {
		return env.tapeDone(req, unit, st, 0), 0
	}

	status := uint32(ssNormal)

	switch r.Outcome {
	case rms.TapeMark, rms.TapeBOT:
		return env.tapeDone(req, unit, ssEndOfFile, 0), 0
	case rms.TapeFormatError:
		return env.tapeDone(req, unit, ssFormat, 0), 0
	case rms.TapeOverrun:
		status = ssDataOverrun
	case rms.TapeDataError:
		status = ssParity
	}

	if data := r.Data; len(data) > 0 {
		at := addr

		if len(data) > int(size) {
			if reverse {
				data = data[len(data)-int(size):]
			} else {
				data = data[:size]
			}
		}

		if reverse {
			at = addr + size - uint32(len(data))
		}

		_ = env.mem.Store(env.cpu, at, data)
	}

	return env.tapeDone(req, unit, status, r.Count), 0
}

// tapeWriteLogical is IO$_WRITELBLK, tapeWritePhysical IO$_WRITEPBLK, and
// tapeWriteVirtual IO$_WRITEVBLK.
func tapeWriteLogical(env *Environment, req *ioRequest) (ioStatus, uint32) {
	return env.tapeWrite(req, tapeLogical)
}

func tapeWritePhysical(env *Environment, req *ioRequest) (ioStatus, uint32) {
	return env.tapeWrite(req, tapePhysical)
}

func tapeWriteVirtual(env *Environment, req *ioRequest) (ioStatus, uint32) {
	return env.tapeWrite(req, tapeVirtual)
}

// tapeWrite writes the p2 bytes at p1 (14 to 65,535) as one block at the
// tape's position. A block under 14 bytes is $QIO's SS$_BADPARAM,
// nothing written (the I/O manual, 3.3.2: "a bad parameter status for
// the QIO request"; R0 rather than the IOSB is unconfirmed). A write
// that leaves the tape at or past EOT is SS$_ENDOFTAPE, the block
// written; the count is the block's size.
func (env *Environment) tapeWrite(req *ioRequest, access tapeAccess) (ioStatus, uint32) {
	unit, done, reject := env.tapeUnit(req, access, true)
	if unit == nil {
		return done, reject
	}

	addr, size := req.p[0], req.p[1]&0xFFFF
	if size < rms.MinTapeBlock {
		return ioStatus{}, ssBadParam
	}

	if !env.accessible(addr, size, vm.AccessRead) {
		return ioStatus{}, ssAccVio
	}

	data, err := loadBytes(env, addr, int(size))
	if err != nil {
		return ioStatus{}, ssAccVio
	}

	r, err := unit.Write([]byte(data))

	return env.tapeWritten(req, unit, r, err), 0
}

// tapeWriteMark is IO$_WRITEOF: a tape mark at the position, its status
// SS$_ENDOFTAPE at or past EOT.
func tapeWriteMark(env *Environment, req *ioRequest) (ioStatus, uint32) {
	unit, done, reject := env.tapeUnit(req, tapeLogical, true)
	if unit == nil {
		return done, reject
	}

	r, err := unit.WriteTapeMark()

	return env.tapeWritten(req, unit, r, err), 0
}

// tapeWritten is the completion of a write or a tape mark whose result
// is r.
func (env *Environment) tapeWritten(req *ioRequest, unit *rms.TapeUnit, r rms.TapeResult, err error) ioStatus {
	if err != nil {
		return env.tapeDone(req, unit, ssParity, 0)
	}

	if st, refused := tapeRefusal(r.Outcome); refused {
		return env.tapeDone(req, unit, st, 0)
	}

	status := uint32(ssNormal)
	if unit.State().EOT {
		status = ssEndOfTape
	}

	return env.tapeDone(req, unit, status, r.Count)
}

// The $MTDEF fields of DEVDEPEND the driver keeps (vmsdef's
// ProbedDefinitions, from testdata/tp197's S01), and the bit VMS 7.1 set
// once its drive had acknowledged a reel, bit 23, which the I/O manual
// names nothing for (tp197's D03, U01, and W01).
var (
	mtBOT        = vmsdef.ProbedDefinitions["MT$M_BOT"]
	mtEOF        = vmsdef.ProbedDefinitions["MT$M_EOF"]
	mtEOT        = vmsdef.ProbedDefinitions["MT$M_EOT"]
	mtHWL        = vmsdef.ProbedDefinitions["MT$M_HWL"]
	mtLost       = vmsdef.ProbedDefinitions["MT$M_LOST"]
	mtDensity    = vmsdef.ProbedDefinitions["MT$M_DENSITY"]
	mtDensityPos = vmsdef.ProbedDefinitions["MT$V_DENSITY"]
	mtUsed       = uint32(1) << 23
)

// The DEVSTS bits VMS 7.1 showed for a tape drive (tp197): %X18 once the
// drive had acknowledged a reel, %X20 more while that reel was valid,
// and %X2000 more while it was write-locked. Their names are unknown.
const (
	tapeStsUsed   = 0x18
	tapeStsValid  = 0x20
	tapeStsLocked = 0x2000
)

// updateTapeDevice brings tape drive d's DEVDEPEND and DEVSTS up to date
// with its unit's state s. A drive that has never acknowledged a reel
// keeps the values STARTUP.COM's DEFINE/DEVICE gave it, as VMS 7.1's
// drives did until a MOUNT first read their reels (tp197's D01 and
// W01): an untouched drive's DEVDEPEND shows neither BOT nor HWL, even
// with a reel in it. From then on, DEVDEPEND has the density, bit 23,
// and the conditions the last operation left: BOT, EOF, EOT, LOST, and
// HWL for a write-locked reel; with the reel unloaded, only the drive's
// own density and bit 23 (U01's %X8004C0).
func updateTapeDevice(d *iodev.Device, s rms.TapeState) {
	if !s.Used {
		return
	}

	dep := d.DevDepend &^ (mtBOT | mtEOF | mtEOT | mtHWL | mtLost | mtDensity)
	dep |= s.Density<<mtDensityPos&mtDensity | mtUsed

	for _, f := range []struct {
		on  bool
		bit uint32
	}{
		{s.BOT, mtBOT}, {s.EOF, mtEOF}, {s.EOT, mtEOT}, {s.Lost, mtLost}, {s.Loaded && s.WriteLocked, mtHWL},
	} {
		if f.on {
			dep |= f.bit
		}
	}

	d.DevDepend = dep

	sts := d.DevSts &^ (tapeStsUsed | tapeStsValid | tapeStsLocked)
	sts |= tapeStsUsed

	if s.Loaded && s.Valid {
		sts |= tapeStsValid

		if s.WriteLocked {
			sts |= tapeStsLocked
		}
	}

	d.DevSts = sts
}

// UpdateTapeDevice brings device's record up to date with its tape
// unit, for what changes a unit outside the driver: MOUNT's PACKACK,
// DISMOUNT's unload (internal/dclcmd). A device that isn't a tape drive
// is left alone.
func (env *Environment) UpdateTapeDevice(device string) {
	d, found := env.System.Devices.Find(device)
	if !found || d.DevClass != iodev.DeviceClassTape || env.Mounts == nil {
		return
	}

	updateTapeDevice(d, env.Mounts.TapeUnit(d.Name).State())
}
