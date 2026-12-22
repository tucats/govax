package corevms

import (
	"cmp"
	"encoding/binary"

	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/security"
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
//     is mounted foreign, when L access to the drive does instead
//     (testdata/drv198's X02);
//   - physical functions (READPBLK, WRITEPBLK, sense and set
//     characteristics, PACKACK, AVAILABLE, DSE, NOP) need PHY_IO, or
//     LOG_IO on a tape mounted foreign (testdata/drv198's X01);
//   - virtual functions (READVBLK, WRITEVBLK) are logical ones on a tape
//     mounted foreign, and refused (SS$_NOPRIV) on a tape not mounted;
//     on a labeled tape they go through the tape ACP (Phase 199).
//
// Logical and physical functions alike work on a reel that isn't
// mounted, once PACKACK has made it valid. Until then, and after an
// AVAILABLE or an unload, a logical function is SS$_VOLINV and a
// physical one SS$_MEDOFL, whether there's a reel in the drive or not
// (testdata/drv198's V01, Y01, and O06).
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
// manual is silent were settled by the probe testdata/drv198; the few
// it didn't reach are the phase doc's Decision 3, unconfirmed.

// tapeFunctions is the magtape driver's function table (ioDrivers).
var tapeFunctions = map[uint32]ioFunc{
	ioCode("IO$_READLBLK"):  tapeReadLogical,
	ioCode("IO$_READPBLK"):  tapeReadPhysical,
	ioCode("IO$_READVBLK"):  tapeReadVirtual,
	ioCode("IO$_WRITELBLK"): tapeWriteLogical,
	ioCode("IO$_WRITEPBLK"): tapeWritePhysical,
	ioCode("IO$_WRITEVBLK"): tapeWriteVirtual,
	ioCode("IO$_WRITEOF"):   tapeWriteMark,

	ioCode("IO$_SKIPRECORD"): tapeSkipRecord,
	ioCode("IO$_SKIPFILE"):   tapeSkipFile,
	ioCode("IO$_REWIND"):     tapeRewind,
	ioCode("IO$_REWINDOFF"):  tapeUnload,
	ioCode("IO$_UNLOAD"):     tapeUnload,
	ioCode("IO$_AVAILABLE"):  tapeAvailable,
	ioCode("IO$_PACKACK"):    tapePackAck,
	ioCode("IO$_DSE"):        tapeErase,
	ioCode("IO$_FLUSH"):      tapeFlush,
	ioCode("IO$_NOP"):        tapeNop,

	// The tape ACP's (tapeacp.go).
	ioCode("IO$_ACCESS"):   tapeACPAccess,
	ioCode("IO$_CREATE"):   tapeCreate,
	ioCode("IO$_DEACCESS"): tapeDeaccess,
	ioCode("IO$_MODIFY"):   tapeModify,

	ioCode("IO$_ACPCONTROL"): tapeACPControl, // tapecontrol.go

	ioCode("IO$_SENSEMODE"): tapeSenseMode,
	ioCode("IO$_SENSECHAR"): tapeSenseChar,
	ioCode("IO$_SETMODE"):   tapeSetMode,
	ioCode("IO$_SETCHAR"):   tapeSetChar,
}

// The statuses the driver gives that this package names nowhere else.
var (
	ssCtrlErr     = vmsdef.Symbols["SS$_CTRLERR"]
	ssDataOverrun = vmsdef.Symbols["SS$_DATAOVERUN"]
	ssEndOfTape   = vmsdef.Symbols["SS$_ENDOFTAPE"]
	ssEndOfVolume = vmsdef.Symbols["SS$_ENDOFVOLUME"]
	ssMedOfl      = vmsdef.Symbols["SS$_MEDOFL"]
	ssParity      = vmsdef.Symbols["SS$_PARITY"]
	ssTapePosLost = vmsdef.Symbols["SS$_TAPEPOSLOST"]
	ssVolInv      = vmsdef.Symbols["SS$_VOLINV"]
	ssWritLckTape = vmsdef.Symbols["SS$_WRITLCK"]
)

// The modifiers the driver reads.
var (
	ioModReverse   = ioCode("IO$M_REVERSE")
	ioModErase     = ioCode("IO$M_ERASE")
	ioModRetension = ioCode("IO$M_RETENSION")
)

// tapeAccess is a function's kind, by who may issue it (this file's
// comment).
type tapeAccess int

const (
	tapeLogical tapeAccess = iota
	tapePhysical
	tapeVirtual
)

// tapeNeeds is what a function asks of the drive beyond its kind.
type tapeNeeds int

const (
	// tapeReads: nothing more.
	tapeReads tapeNeeds = iota

	// tapeWrites: the function writes, which a tape mounted /NOWRITE (or
	// write-locked when it was mounted) refuses in R0 with SS$_WRITLCK,
	// whatever the function's kind (testdata/drv198's O05).
	tapeWrites

	// tapeAnyVolume: the function works whether the volume is valid or
	// not (PACKACK and AVAILABLE); the unit refuses it for an empty
	// drive.
	tapeAnyVolume
)

// tapeUnit is the gate every tape function passes: who may issue it,
// and whether the drive is ready for it. It returns the drive's unit, or
// the request's end: reject for $QIO's R0 (SS$_NOPRIV, SS$_WRITLCK), or
// a completion status when the function can't go on (SS$_VOLINV,
// SS$_MEDOFL), the IOSB's DEVDEPEND the device's as it was.
func (env *Environment) tapeUnit(req *ioRequest, access tapeAccess, needs tapeNeeds) (*rms.TapeUnit, ioStatus, uint32) {
	d := req.channel.Device

	if env.Mounts == nil {
		return nil, ioStatus{status: ssDevNotMnt}, 0
	}

	mount, mounted := env.Mounts.TapeMounted(d.Name)
	foreign := mounted && mount.Foreign

	switch access {
	case tapePhysical:
		rule := ruleTapePhysical
		if foreign {
			rule = ruleTapePhysicalForeign
		}

		if st := env.requirePrivilege(rule); st != 0 {
			return nil, ioStatus{}, st
		}

	case tapeLogical:
		// A foreign tape's logical functions need L access to the drive
		// of a process without the privilege.
		switch {
		case env.holdsPrivilege(ruleTapeLogical):
		case !foreign:
			return nil, ioStatus{}, ruleTapeLogical.Status
		default:
			o := deviceObject{env: env, name: d.Name}
			if !env.deviceAccess(d.Name, o.Profile(), eventQIO, security.Logical) {
				return nil, ioStatus{}, ssNoPriv
			}
		}

	case tapeVirtual:
		// A virtual function needs no privilege on a mounted tape (the
		// ACP decides), and is refused on one that isn't mounted, as VMS
		// 7.1 refused it (testdata/drv198's V01).
		if !mounted {
			return nil, ioStatus{}, ssNoPriv
		}
	}

	if needs == tapeWrites && mounted && !mount.Writable {
		return nil, ioStatus{}, ssWritLckTape
	}

	unit := env.Mounts.TapeUnit(d.Name)

	if needs != tapeAnyVolume {
		if s := unit.State(); !s.Loaded || !s.Valid {
			status := uint32(ssVolInv)
			if access == tapePhysical {
				status = ssMedOfl
			}

			return nil, env.tapeDone(req, unit, status, 0), 0
		}
	}

	return unit, ioStatus{}, 0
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
	if env.labeledTape(req) {
		return env.tapeReadFile(req)
	}

	return env.tapeRead(req, tapeVirtual)
}

// tapeTransfer is the check a read or a write makes of its buffer, p2
// bytes long, before anything else: a transfer of 0 bytes is done at
// once, successfully, the IOSB's DEVDEPEND 0; one of 1 to 13 bytes is
// $QIO's SS$_BADPARAM (the I/O manual, 3.3: "a bad parameter status").
// VMS 7.1 answered both before it looked at the drive
// (testdata/drv198's R01 and W01). done says the request is over, with
// status and reject.
func tapeTransfer(size uint32) (status ioStatus, reject uint32, done bool) {
	switch {
	case size == 0:
		return ioStatus{status: ssNormal}, 0, true
	case size < rms.MinTapeBlock:
		return ioStatus{}, ssBadParam, true
	}

	return ioStatus{}, 0, false
}

// tapeRead reads the next block into the buffer at p1, p2 bytes long
// (14 to 65,535), forward or, with IO$M_REVERSE, backward.
//
// Either way, the block fills the buffer from p1, its bytes in the order
// they are on the tape. (The I/O manual has a reverse read fill the
// buffer from its top down, the block ending at p1+p2; VMS 7.1's TU81 on
// simh's TQ put it at p1, testdata/drv198's R02.) A block larger than
// the buffer is SS$_DATAOVERUN with the block's first bytes, either
// way, and its whole size as the count (R02, Q01). A tape mark, and a
// reverse read at BOT, are SS$_ENDOFFILE with a count of 0. At or past
// EOT a read's status is still SS$_NORMAL. A block longer than the TQ
// reads is SS$_CTRLERR, its size as the count (the IOSB's word keeps
// the low 16 bits), the position lost (Q01).
func (env *Environment) tapeRead(req *ioRequest, access tapeAccess) (ioStatus, uint32) {
	addr, size := req.p[0], req.p[1]&0xFFFF
	if done, reject, over := tapeTransfer(size); over {
		return done, reject
	}

	unit, done, reject := env.tapeUnit(req, access, tapeReads)
	if unit == nil {
		if access == tapePhysical && done.status == ssMedOfl {
			done.info = env.tapeHideBOT(req)
		}

		return done, reject
	}

	if !env.accessible(addr, size, vm.AccessWrite) {
		return ioStatus{}, ssAccVio
	}

	r, err := unit.Read(req.modified(ioModReverse), int(size))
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
		return env.tapeDone(req, unit, ssCtrlErr, r.Count), 0
	case rms.TapeOverrun:
		status = ssDataOverrun
	case rms.TapeDataError:
		status = ssParity
	}

	if data := r.Data; len(data) > 0 {
		if len(data) > int(size) {
			data = data[:size]
		}

		_ = env.mem.Store(env.cpu, addr, data)
	}

	return env.tapeDone(req, unit, status, r.Count), 0
}

// tapeHideBOT is a physical transfer refused because the drive's volume
// isn't valid: the drive no longer reports BOT (rms.TapeUnit's HideBOT),
// and the device's DEVDEPEND, which it returns for the IOSB, shows it.
func (env *Environment) tapeHideBOT(req *ioRequest) uint32 {
	d := req.channel.Device
	unit := env.Mounts.TapeUnit(d.Name)
	unit.HideBOT()
	updateTapeDevice(d, unit.State())

	return d.DevDepend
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
	if env.labeledTape(req) {
		return env.tapeWriteFile(req)
	}

	return env.tapeWrite(req, tapeVirtual)
}

// tapeWrite writes the p2 bytes at p1 (14 to 65,535) as one block at the
// tape's position (tapeTransfer for 0 to 13 bytes). A write that leaves
// the tape at or past EOT is SS$_ENDOFTAPE, the block written; the count
// is the block's size.
//
// With IO$M_ERASE (logical and physical writes only) it writes nothing
// and erases the tape instead, as IO$_DSE does (tapeErase): the modifier
// "takes no arguments".
func (env *Environment) tapeWrite(req *ioRequest, access tapeAccess) (ioStatus, uint32) {
	if req.modified(ioModErase) && access != tapeVirtual {
		return env.tapeEraseAs(req, access)
	}

	addr, size := req.p[0], req.p[1]&0xFFFF
	if done, reject, over := tapeTransfer(size); over {
		return done, reject
	}

	unit, done, reject := env.tapeUnit(req, access, tapeWrites)
	if unit == nil {
		if access == tapePhysical && done.status == ssMedOfl {
			done.info = env.tapeHideBOT(req)
		}

		return done, reject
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
	unit, done, reject := env.tapeUnit(req, tapeLogical, tapeWrites)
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

	// The reel ran out, past its EOT marker: nothing was written
	// (docs/SECURITY.md, S3-2).
	if r.Outcome == rms.TapeEOT {
		return env.tapeDone(req, unit, ssEndOfTape, 0)
	}

	status := uint32(ssNormal)
	if unit.State().EOT {
		status = ssEndOfTape
	}

	return env.tapeDone(req, unit, status, r.Count)
}

// tapeSkipCount is a skip's P1: a count of blocks or files, forward when
// positive and in reverse when negative, at most 32,767 either way (the
// I/O manual, 3.3). The driver takes the low word as a signed number
// (unconfirmed: what VMS makes of a count beyond a word).
func tapeSkipCount(p1 uint32) int { return int(int16(p1)) }

// tapeSkipStatus is the status of a skip that ended as r: SS$_NORMAL for
// one that skipped all it was asked to, or ran back to BOT; a tape mark
// SS$_ENDOFFILE; the logical end of the volume SS$_ENDOFVOLUME; EOT
// SS$_ENDOFTAPE; the end of the data SS$_PARITY (the phase doc's
// Decision 3 for those the manual doesn't name).
func tapeSkipStatus(r rms.TapeResult) uint32 {
	if st, refused := tapeRefusal(r.Outcome); refused {
		return st
	}

	switch r.Outcome {
	case rms.TapeMark:
		return ssEndOfFile
	case rms.TapeEndOfVolume:
		return ssEndOfVolume
	case rms.TapeEOT:
		return ssEndOfTape
	case rms.TapeDataError:
		return ssParity
	}

	return ssNormal
}

// tapeSkipRecord is IO$_SKIPRECORD: skip p1 blocks (rms.TapeUnit's
// SkipRecords). The IOSB's count is the blocks skipped, unsigned, and a
// tape mark that stopped the skip counts as one more.
func tapeSkipRecord(env *Environment, req *ioRequest) (ioStatus, uint32) {
	unit, done, reject := env.tapeUnit(req, tapeLogical, tapeReads)
	if unit == nil {
		return done, reject
	}

	r, err := unit.SkipRecords(tapeSkipCount(req.p[0]))
	if err != nil {
		return env.tapeDone(req, unit, ssParity, r.Count), 0
	}

	return env.tapeDone(req, unit, tapeSkipStatus(r), r.Count), 0
}

// tapeSkipFile is IO$_SKIPFILE: skip p1 files (rms.TapeUnit's
// SkipFiles), the IOSB's count the files skipped. Forward, two tape
// marks in a row stop it between them with SS$_ENDOFVOLUME (the I/O
// manual, 3.3.5.1). IO$M_ALLOWFAST, the SCSI drives' faster skip, is
// the same skip on a TU81.
func tapeSkipFile(env *Environment, req *ioRequest) (ioStatus, uint32) {
	unit, done, reject := env.tapeUnit(req, tapeLogical, tapeReads)
	if unit == nil {
		return done, reject
	}

	r, err := unit.SkipFiles(tapeSkipCount(req.p[0]))
	if err != nil {
		return env.tapeDone(req, unit, ssParity, r.Count), 0
	}

	return env.tapeDone(req, unit, tapeSkipStatus(r), r.Count), 0
}

// tapeRewind is IO$_REWIND: the tape to BOT, which finds a lost position
// again. IO$M_NOWAIT changes nothing here (a rewind is done at once);
// IO$M_RETENSION, which a TU81 can't do, is SS$_ILLIOFUNC in the IOSB,
// the tape left where it is (the I/O manual, 3.3.3; testdata/drv198's
// N01).
func tapeRewind(env *Environment, req *ioRequest) (ioStatus, uint32) {
	unit, done, reject := env.tapeUnit(req, tapeLogical, tapeReads)
	if unit == nil {
		return done, reject
	}

	if req.modified(ioModRetension) {
		return env.tapeDone(req, unit, ssIllIoFunc, 0), 0
	}

	r := unit.Rewind()
	st, _ := tapeRefusal(r.Outcome)

	return env.tapeDone(req, unit, cmp.Or(st, ssNormal), 0), 0
}

// tapeUnload is IO$_UNLOAD and IO$_REWINDOFF, which the I/O manual makes
// the same: rewind the tape and unload it. The reel leaves the drive
// (rms.TapeUnit's Unload, the phase doc's Decision 5), as simh's TQ
// took it out; the drive is empty afterwards.
func tapeUnload(env *Environment, req *ioRequest) (ioStatus, uint32) {
	unit, done, reject := env.tapeUnit(req, tapeLogical, tapeReads)
	if unit == nil {
		return done, reject
	}

	if req.modified(ioModRetension) {
		return env.tapeDone(req, unit, ssIllIoFunc, 0), 0
	}

	r, err := unit.Unload()
	st, _ := tapeRefusal(r.Outcome)

	if err != nil {
		st = ssParity
	}

	return env.tapeDone(req, unit, cmp.Or(st, ssNormal), 0), 0
}

// tapeAvailable is IO$_AVAILABLE, a physical function: the volume no
// longer valid, the tape rewound and left in the drive.
func tapeAvailable(env *Environment, req *ioRequest) (ioStatus, uint32) {
	unit, done, reject := env.tapeUnit(req, tapePhysical, tapeAnyVolume)
	if unit == nil {
		return done, reject
	}

	r := unit.Available()
	st, _ := tapeRefusal(r.Outcome)

	return env.tapeDone(req, unit, cmp.Or(st, ssNormal), 0), 0
}

// tapePackAck is IO$_PACKACK, a physical function: the reel in the drive
// acknowledged, its volume valid ("the first function issued when a
// volume is placed in a magnetic tape drive", the I/O manual, 3.3.14).
func tapePackAck(env *Environment, req *ioRequest) (ioStatus, uint32) {
	unit, done, reject := env.tapeUnit(req, tapePhysical, tapeAnyVolume)
	if unit == nil {
		return done, reject
	}

	r := unit.PackAck()
	st, _ := tapeRefusal(r.Outcome)

	return env.tapeDone(req, unit, cmp.Or(st, ssNormal), 0), 0
}

// tapeErase is IO$_DSE, data security erase, a physical function: the
// tape erased from its position to its end, then rewound (rms.TapeUnit's
// Erase: an end-of-medium marker, as simh's TQ erases).
func tapeErase(env *Environment, req *ioRequest) (ioStatus, uint32) {
	return env.tapeEraseAs(req, tapePhysical)
}

// tapeEraseAs is an erase asked for as a function of kind access: IO$_DSE,
// or a write with IO$M_ERASE.
func (env *Environment) tapeEraseAs(req *ioRequest, access tapeAccess) (ioStatus, uint32) {
	unit, done, reject := env.tapeUnit(req, access, tapeWrites)
	if unit == nil {
		return done, reject
	}

	r, err := unit.Erase()
	st, _ := tapeRefusal(r.Outcome)

	if err != nil {
		st = ssParity
	}

	return env.tapeDone(req, unit, cmp.Or(st, ssNormal), 0), 0
}

// tapeFlush is IO$_FLUSH: wait until the drive's cache is on the tape. A
// govax reel's writes are in its file when each write completes, so
// there is nothing to wait for.
func tapeFlush(env *Environment, req *ioRequest) (ioStatus, uint32) {
	unit, done, reject := env.tapeUnit(req, tapeLogical, tapeReads)
	if unit == nil {
		return done, reject
	}

	return env.tapeDone(req, unit, ssNormal, 0), 0
}

// tapeNop is IO$_NOP: nothing done, a physical function's checks made
// (SS$_MEDOFL before a PACKACK, testdata/drv198's V01 and N01).
func tapeNop(env *Environment, req *ioRequest) (ioStatus, uint32) {
	unit, done, reject := env.tapeUnit(req, tapePhysical, tapeReads)
	if unit == nil {
		return done, reject
	}

	return env.tapeDone(req, unit, ssNormal, 0), 0
}

// tapeSenseMode is IO$_SENSEMODE (logical, LOG_IO) and tapeSenseChar
// IO$_SENSECHAR (physical, PHY_IO): the characteristics in the IOSB's
// second longword, and, given a buffer at p1, in it too (tapeSense).
func tapeSenseMode(env *Environment, req *ioRequest) (ioStatus, uint32) {
	return env.tapeSense(req, tapeLogical)
}

func tapeSenseChar(env *Environment, req *ioRequest) (ioStatus, uint32) {
	return env.tapeSense(req, tapePhysical)
}

// tapeCharsLength is the length of a sense or set function's buffer:
// 12 bytes for a p2 of 12 or more, else 8 (the I/O manual, 3.3.9 and
// 3.3.10, which names only 8 and 12). VMS 7.1 wrote 8 bytes for a p2 of
// 4 as for 8 (testdata/drv198's P01); what it does with 1 to 3 is
// unconfirmed, and 8 here.
func tapeCharsLength(p2 uint32) uint32 {
	if p2&0xFFFF >= 12 {
		return 12
	}

	return 8
}

// tapeSense senses the drive's characteristics (the I/O manual, 3.3.9).
// The IOSB's second longword is DEVDEPEND, as every function's is, its
// density PE 1600 after a sense (rms.TapeDensity). With a buffer at p1
// (p2 bytes, tapeCharsLength), the buffer gets, as Figure 3.3 lays it
// out: the device class (DC$_TAPE) in its first byte, the type in its
// second, and the default buffer size in its high word; DEVDEPEND; and,
// in 12 bytes, the extended characteristics, which the manual makes the
// same as DVI$_DEVDEPEND2. (How VMS packs "the tape densities that the
// drive supports" in that longword is unconfirmed; govax gives
// DEVDEPEND2 as it is, %X104 for a TU81.) A sense the drive refuses
// leaves the buffer alone; VMS 7.1 wrote something meaningless there.
func (env *Environment) tapeSense(req *ioRequest, access tapeAccess) (ioStatus, uint32) {
	unit, done, reject := env.tapeUnit(req, access, tapeReads)
	if unit == nil {
		return done, reject
	}

	unit.Sensed()

	d := req.channel.Device
	updateTapeDevice(d, unit.State())

	if req.p[0] != 0 {
		n := tapeCharsLength(req.p[1])

		if !env.accessible(req.p[0], n, vm.AccessWrite) {
			return ioStatus{}, ssAccVio
		}

		var b [12]byte

		binary.LittleEndian.PutUint32(b[0:], uint32(d.DevClass)&0xFF|d.DevType&0xFF<<8|d.DevBufSize&0xFFFF<<16)
		binary.LittleEndian.PutUint32(b[4:], d.DevDepend)
		binary.LittleEndian.PutUint32(b[8:], d.DevDepend2)

		_ = env.mem.Store(env.cpu, req.p[0], b[:n])
	}

	return env.tapeDone(req, unit, ssNormal, 0), 0
}

// tapeSetMode is IO$_SETMODE (logical, LOG_IO) and tapeSetChar
// IO$_SETCHAR (physical, PHY_IO): new characteristics from the buffer
// at p1 (tapeSet).
func tapeSetMode(env *Environment, req *ioRequest) (ioStatus, uint32) {
	return env.tapeSet(req, tapeLogical)
}

func tapeSetChar(env *Environment, req *ioRequest) (ioStatus, uint32) {
	return env.tapeSet(req, tapePhysical)
}

// tapeSet sets the drive's characteristics from the buffer at p1, p2
// bytes long (tapeCharsLength), as the I/O manual's 3.3.10 lays it out.
// Whatever density the second longword asks for, NRZI 800 included, the
// drive takes the set, and reports GCR 6250 afterwards
// (rms.TapeDensity; testdata/drv198's P01). The format is always
// Normal-11, the only one, and even parity, which only NRZI recording
// has, is ignored, as the manual says it is for PE and GCR. A 12-byte
// buffer's extended characteristics are a TU81-Plus's caching, which a
// TU81 hasn't: ignored. The first longword's high word sets the
// default buffer size (P01), and SETCHAR's second byte the drive's type
// as well.
//
// The manual's way to change one characteristic is to sense them all,
// change it, and set them back: a set replaces them all.
func (env *Environment) tapeSet(req *ioRequest, access tapeAccess) (ioStatus, uint32) {
	unit, done, reject := env.tapeUnit(req, access, tapeReads)
	if unit == nil {
		return done, reject
	}

	n := tapeCharsLength(req.p[1])
	if req.p[0] == 0 {
		return ioStatus{}, ssBadParam
	}

	if !env.accessible(req.p[0], n, vm.AccessRead) {
		return ioStatus{}, ssAccVio
	}

	b, err := loadBytes(env, req.p[0], int(n))
	if err != nil {
		return ioStatus{}, ssAccVio
	}

	unit.SetCharacteristics()

	first := binary.LittleEndian.Uint32([]byte(b[0:4]))
	d := req.channel.Device
	d.DevBufSize = first >> 16

	if access == tapePhysical {
		d.DevType = first >> 8 & 0xFF
	}

	return env.tapeDone(req, unit, ssNormal, 0), 0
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
// drive had acknowledged a reel, %X20 more while the reel in it had been
// acknowledged since it was loaded (an AVAILABLE didn't clear it,
// testdata/drv198's V02), and %X2000 more while it was write-locked.
// Their names are unknown.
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

	if s.Loaded && s.Acknowledged {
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
// is left alone. A labeled volume set's drive is named for the volume
// now in it: after a switch, VMS 7.1's SHOW DEVICE gave the second
// volume's label (testdata/rms200b's W01).
func (env *Environment) UpdateTapeDevice(device string) {
	d, found := env.System.Devices.Find(device)
	if !found || d.DevClass != iodev.DeviceClassTape || env.Mounts == nil {
		return
	}

	updateTapeDevice(d, env.Mounts.TapeUnit(d.Name).State())

	if m, mounted := env.Mounts.TapeMounted(d.Name); mounted && m.Labeled() && m.Volume.ID != "" {
		d.VolName = m.Volume.ID
	}
}
