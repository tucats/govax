package corevms

import (
	"cmp"
	"encoding/binary"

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

	ioCode("IO$_SKIPRECORD"): tapeSkipRecord,
	ioCode("IO$_SKIPFILE"):   tapeSkipFile,
	ioCode("IO$_REWIND"):     tapeRewind,
	ioCode("IO$_REWINDOFF"):  tapeUnload,
	ioCode("IO$_UNLOAD"):     tapeUnload,
	ioCode("IO$_AVAILABLE"):  tapeAvailable,
	ioCode("IO$_PACKACK"):    tapePackAck,
	ioCode("IO$_DSE"):        tapeErase,
	ioCode("IO$_FLUSH"):      tapeFlush,

	ioCode("IO$_SENSEMODE"): tapeSenseMode,
	ioCode("IO$_SENSECHAR"): tapeSenseChar,
	ioCode("IO$_SETMODE"):   tapeSetMode,
	ioCode("IO$_SETCHAR"):   tapeSetChar,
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
//
// With IO$M_ERASE (logical and physical writes only) it writes nothing
// and erases the tape instead, as IO$_DSE does (tapeErase): the modifier
// "takes no arguments".
func (env *Environment) tapeWrite(req *ioRequest, access tapeAccess) (ioStatus, uint32) {
	if req.modified(ioModErase) && access != tapeVirtual {
		return env.tapeEraseAs(req, access)
	}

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
	unit, done, reject := env.tapeUnit(req, tapeLogical, false)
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
	unit, done, reject := env.tapeUnit(req, tapeLogical, false)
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
// IO$M_RETENSION, which a TU81 can't do, is SS$_ILLIOFUNC (the I/O
// manual, 3.3.3; R0 rather than the IOSB is unconfirmed).
func tapeRewind(env *Environment, req *ioRequest) (ioStatus, uint32) {
	if req.modified(ioModRetension) {
		return ioStatus{}, ssIllIoFunc
	}

	unit, done, reject := env.tapeUnit(req, tapeLogical, false)
	if unit == nil {
		return done, reject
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
	if req.modified(ioModRetension) {
		return ioStatus{}, ssIllIoFunc
	}

	unit, done, reject := env.tapeUnit(req, tapeLogical, false)
	if unit == nil {
		return done, reject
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
	unit, done, reject := env.tapeUnit(req, tapePhysical, false)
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
	unit, done, reject := env.tapeUnit(req, tapePhysical, false)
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
	unit, done, reject := env.tapeUnit(req, access, true)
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
	unit, done, reject := env.tapeUnit(req, tapeLogical, false)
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

// tapeCharsLength is the length of a sense or set function's buffer: p2,
// where 0 means 8 bytes; 8 to 11 bytes are 8, and 12 or more 12 (the I/O
// manual, 3.3.9 and 3.3.10, which names only 8 and 12; what VMS does with
// the others is unconfirmed). Under 8 bytes is 0, a bad parameter.
func tapeCharsLength(p2 uint32) uint32 {
	switch p2 &= 0xFFFF; {
	case p2 == 0:
		return 8
	case p2 >= 12:
		return 12
	case p2 >= 8:
		return 8
	}

	return 0
}

// tapeSense senses the drive's characteristics (the I/O manual, 3.3.9).
// The IOSB's second longword is DEVDEPEND, as every function's is. With
// a buffer at p1 (p2 bytes, tapeCharsLength), the buffer gets, as Figure
// 3.3 lays it out: the device class (DC$_TAPE) in its first byte, the
// type in its second, and the default buffer size in its high word;
// DEVDEPEND; and, in 12 bytes, the extended characteristics, which the
// manual makes the same as DVI$_DEVDEPEND2. (How VMS packs "the tape
// densities that the drive supports" in that longword is unconfirmed;
// govax gives DEVDEPEND2 as it is, %X104 for a TU81.)
func (env *Environment) tapeSense(req *ioRequest, access tapeAccess) (ioStatus, uint32) {
	unit, done, reject := env.tapeUnit(req, access, false)
	if unit == nil {
		return done, reject
	}

	d := req.channel.Device
	updateTapeDevice(d, unit.State())

	if req.p[0] != 0 {
		n := tapeCharsLength(req.p[1])
		if n == 0 {
			return ioStatus{}, ssBadParam
		}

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

// The densities a TU81 records: PE 1600 and GCR 6250, and MT$K_DEFAULT,
// the drive's choice ($MTDEF's codes).
var tapeDensities = map[uint32]bool{
	vmsdef.ProbedDefinitions["MT$K_DEFAULT"]:  true,
	vmsdef.ProbedDefinitions["MT$K_PE_1600"]:  true,
	vmsdef.ProbedDefinitions["MT$K_GCR_6250"]: true,
}

// tapeSet sets the drive's characteristics from the buffer at p1, p2
// bytes long (tapeCharsLength; 8 by default), as the I/O manual's 3.3.10
// lays it out. The second longword's density takes effect only at BOT
// (elsewhere it is ignored, unconfirmed), and a density a TU81 doesn't
// record (NRZI 800, a cartridge's 833) is SS$_BADPARAM (unconfirmed).
// The format is always Normal-11, the only one, and even parity, which
// only NRZI recording has, is ignored, as the manual says it is for PE
// and GCR. A 12-byte buffer's extended characteristics are a TU81-Plus's
// caching, which a TU81 hasn't: ignored. SETCHAR's first longword sets
// the drive's type (its second byte) and default buffer size (its high
// word) as well.
//
// The manual's way to change one characteristic is to sense them all,
// change it, and set them back: a set replaces them all.
func (env *Environment) tapeSet(req *ioRequest, access tapeAccess) (ioStatus, uint32) {
	unit, done, reject := env.tapeUnit(req, access, false)
	if unit == nil {
		return done, reject
	}

	n := tapeCharsLength(req.p[1])
	if n == 0 || req.p[0] == 0 {
		return ioStatus{}, ssBadParam
	}

	if !env.accessible(req.p[0], n, vm.AccessRead) {
		return ioStatus{}, ssAccVio
	}

	b, err := loadBytes(env, req.p[0], int(n))
	if err != nil {
		return ioStatus{}, ssAccVio
	}

	chars := binary.LittleEndian.Uint32([]byte(b[4:8]))

	density := chars & mtDensity >> mtDensityPos
	if !tapeDensities[density] {
		return env.tapeDone(req, unit, ssBadParam, 0), 0
	}

	unit.SetDensity(density)

	if access == tapePhysical {
		first := binary.LittleEndian.Uint32([]byte(b[0:4]))
		d := req.channel.Device
		d.DevType = first >> 8 & 0xFF
		d.DevBufSize = first >> 16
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
