package corevms

import (
	"errors"

	"github.com/tucats/govax/internal/ansilabel"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vm"
	"github.com/tucats/govax/internal/vmsdef"
)

// The tape ACP's functions (docs/planning/PHASE-199 - ANSI tape
// volumes.md, subtask 4): $QIO's file functions on a channel to a tape
// drive whose tape is mounted as a labeled volume. The I/O User's
// Reference Manual's chapter 1 gives them, with the same arguments as a
// disk's (diskdriver.go):
//
//	p1  the FIB's descriptor          p2  the file name's descriptor
//	p3  a word for the result name's length
//	p4  the result name's descriptor  p5  an attribute list
//
//   - IO$_CREATE (with IO$M_CREATE) writes a new file's header labels:
//     at the end of the volume, at its beginning with FIB$V_REWIND in
//     FIB$L_ACCTL (what was on the tape overwritten), or at the current
//     position with FIB$V_CURPOS. p5's record attributes make its HDR2
//     and HDR3, and its expiration date its HDR1's. With IO$M_ACCESS the
//     file is opened for writing; without it the file is closed, empty.
//     Without IO$M_CREATE nothing happens.
//   - IO$_ACCESS looks a name up, from the current position or from the
//     beginning with FIB$V_REWIND, wildcards with FIB$V_WILD in
//     FIB$W_NMCTL and the context in FIB$L_WCC; with no name, the file
//     whose ID the FIB gives. The file ID goes in the FIB, the name and
//     version found through p3 and p4, and p5's attributes are read.
//     With IO$M_ACCESS the file is opened, for writing with FIB$M_WRITE
//     (at its beginning with FIB$V_UPDATE, else after its end); with
//     IO$M_CREATE a name not found is created.
//   - IO$_READVBLK and IO$_WRITEVBLK read and write the file's next
//     block (p3, a disk's block number, is ignored).
//   - IO$_DEACCESS closes the file, writing its trailer labels if it was
//     written.
//   - IO$_MODIFY "returns success, but no action is performed."
//
// The file is rms's (rms.TapeFile); one file is accessed on a volume at a
// time. A tape mounted foreign has no ACP: its file functions are
// SS$_ILLIOFUNC (unconfirmed), and a tape not mounted SS$_DEVNOTMOUNT.

// FIB bits the tape ACP reads ($FIBDEF): FIB$L_ACCTL's REWIND, CURPOS,
// and UPDATE, and FIB$W_NMCTL's WILD.
var (
	fibMRewind = vmsdef.Symbols["FIB$M_REWIND"]
	fibMCurPos = vmsdef.Symbols["FIB$M_CURPOS"]
	fibMUpdate = vmsdef.Symbols["FIB$M_UPDATE"]
	fibMWild   = vmsdef.Symbols["FIB$M_WILD"]
)

// The statuses the tape ACP gives that this package names nowhere else.
var (
	ssFilNotExp = vmsdef.Symbols["SS$_FILNOTEXP"]
	ssNoSuchFil = vmsdef.Symbols["SS$_NOSUCHFILE"]
)

// tapeACPStatus is err's status: the tape ACP's own failures, a drive's
// refusal, or acpStatus's.
func tapeACPStatus(err error) uint32 {
	var te *rms.TapeError

	switch {
	case errors.Is(err, rms.ErrTapeNotLabeled):
		return ssDevNotMnt
	case errors.Is(err, rms.ErrTapeNotExpired):
		return ssFilNotExp
	case errors.Is(err, rms.ErrTapeFileWriting):
		return ssIllIoFunc
	case errors.Is(err, rms.ErrTapeBadName):
		return vmsdef.Symbols["SS$_BADFILENAME"]
	case errors.As(err, &te):
		if st, refused := tapeRefusal(te.Outcome); refused {
			return st
		}

		return ssParity
	}

	return acpStatus(err)
}

// tapeACPMount checks that req's drive has a labeled volume mounted: the
// request's end otherwise (SS$_DEVNOTMOUNT, or SS$_ILLIOFUNC for a tape
// mounted foreign).
func (env *Environment) tapeACPMount(req *ioRequest) (ioStatus, bool) {
	if env.Mounts == nil {
		return ioStatus{status: ssDevNotMnt}, false
	}

	m, mounted := env.Mounts.TapeMounted(req.channel.Device.Name)

	switch {
	case !mounted:
		return ioStatus{status: ssDevNotMnt}, false
	case m.Foreign:
		return ioStatus{status: ssIllIoFunc}, false
	}

	return ioStatus{}, true
}

// tapeToday is the system's date, as a tape label keeps it.
func (env *Environment) tapeToday() ansilabel.Date {
	return ansilabel.DateOf(vmsdef.GoTime(env.System.now()))
}

// tapeACPDone completes an ACP function: the device's record brought up
// to date with the unit (the tape moved), and status.
func (env *Environment) tapeACPDone(req *ioRequest, status uint32) ioStatus {
	d := req.channel.Device
	updateTapeDevice(d, env.Mounts.TapeUnit(d.Name).State())

	return ioStatus{status: status, info: d.DevDepend}
}

// tapeACPAccess is IO$_ACCESS on a tape (this file's comment).
func tapeACPAccess(env *Environment, req *ioRequest) (ioStatus, uint32) {
	if req.modified(ioModDelete) {
		return ioStatus{}, ssIllIoFunc
	}

	if done, ok := env.tapeACPMount(req); !ok {
		return done, 0
	}

	f, ok := env.readFIB(req.p[0])
	if !ok {
		return ioStatus{}, ssAccVio
	}

	attrs, st := env.readAttributeList(req.p[4], false)

	switch st {
	case ssAccVio:
		return ioStatus{}, ssAccVio
	case ssBadAttrib:
		return ioStatus{status: ssBadAttrib}, 0
	}

	c := req.channel
	open := req.modified(ioModAccess)

	if open && c.tape != nil {
		return ioStatus{status: ssFilAlrAcc}, 0
	}

	name, ok := env.diskFileName(req)
	if !ok {
		return ioStatus{}, ssAccVio
	}

	device := c.Device.Name
	look := rms.TapeLookup{Name: name, ID: f.fid, Rewind: f.acctl&fibMRewind != 0}

	if f.nmctl&fibMWild != 0 {
		look.Context = int(f.wcc)
	}

	if name == "" && f.fid == (rms.FileID{}) {
		return ioStatus{status: ssBadParam}, 0
	}

	status := uint32(ssNormal)

	info, err := env.Mounts.TapeACPLookup(device, look)
	if errors.Is(err, rms.ErrACPNoSuchFile) && req.modified(ioModCreate) && name != "" {
		create := rms.TapeCreate{Name: name, Today: env.tapeToday()}

		file, created, cerr := env.Mounts.TapeACPCreate(device, create, open)
		if cerr != nil {
			return env.tapeACPDone(req, tapeACPStatus(cerr)), 0
		}

		c.tape, info, err, status = file, created, nil, ssCreated
		open = false // accessed already, if it was asked for
	}

	if err != nil {
		return env.tapeACPDone(req, tapeACPStatus(err)), 0
	}

	env.storeFID(f, fibFID, info.ID)

	if look.Context != 0 || f.nmctl&fibMWild != 0 {
		env.storeFIBLong(f, fibWCC, uint32(info.Index))
	}

	if !env.storeResultName(req, info.Spec) {
		return ioStatus{}, ssAccVio
	}

	if open {
		a := rms.TapeAccess{Write: f.acctl&fibMWrite != 0, Update: f.acctl&fibMUpdate != 0, Today: env.tapeToday()}

		file, err := env.Mounts.TapeACPAccess(device, info, a)
		if err != nil {
			return env.tapeACPDone(req, tapeACPStatus(err)), 0
		}

		c.tape = file
	}

	if len(attrs) > 0 {
		var values rms.ACPAttributes

		if c.tape != nil {
			values = c.tape.Attributes()
		} else if values, err = env.Mounts.TapeACPAttributes(device, info); err != nil {
			return env.tapeACPDone(req, tapeACPStatus(err)), 0
		}

		env.storeAttributes(attrs, &values)
	}

	return env.tapeACPDone(req, status), 0
}

// tapeCreate is IO$_CREATE on a tape (this file's comment).
func tapeCreate(env *Environment, req *ioRequest) (ioStatus, uint32) {
	if req.modified(ioModDelete) {
		return ioStatus{}, ssIllIoFunc
	}

	if done, ok := env.tapeACPMount(req); !ok {
		return done, 0
	}

	f, ok := env.readFIB(req.p[0])
	if !ok {
		return ioStatus{}, ssAccVio
	}

	if !req.modified(ioModCreate) {
		return ioStatus{status: ssNormal}, 0
	}

	c := req.channel
	open := req.modified(ioModAccess)

	if open && c.tape != nil {
		return ioStatus{status: ssFilAlrAcc}, 0
	}

	name, ok := env.diskFileName(req)
	if !ok {
		return ioStatus{}, ssAccVio
	}

	attrs, st := env.readAttributeList(req.p[4], true)

	switch st {
	case ssAccVio:
		return ioStatus{}, ssAccVio
	case ssBadAttrib:
		return ioStatus{status: ssBadAttrib}, 0
	}

	change, ok := env.attributeChange(attrs)
	if !ok {
		return ioStatus{}, ssAccVio
	}

	create := rms.TapeCreate{
		Name: name, Rewind: f.acctl&fibMRewind != 0, CurrentPosition: f.acctl&fibMCurPos != 0,
		Today: env.tapeToday(),
	}

	if change != nil {
		a := &rms.ACPAttributes{}
		change(a)
		create.Attributes = a
	}

	file, info, err := env.Mounts.TapeACPCreate(c.Device.Name, create, open)
	if err != nil {
		return env.tapeACPDone(req, tapeACPStatus(err)), 0
	}

	c.tape = file
	env.storeFID(f, fibFID, info.ID)

	if !env.storeResultName(req, info.Spec) {
		return ioStatus{}, ssAccVio
	}

	return env.tapeACPDone(req, ssNormal), 0
}

// tapeDeaccess is IO$_DEACCESS on a tape: the channel's file closed,
// its trailer labels written if it was written. p5's attributes change
// nothing on a tape (unconfirmed).
func tapeDeaccess(env *Environment, req *ioRequest) (ioStatus, uint32) {
	c := req.channel
	if c.tape == nil {
		return ioStatus{status: ssFilNotAcc}, 0
	}

	if _, fail := env.writeAttributeList(req); fail != nil {
		return fail.iosb, fail.r0
	}

	file := c.tape
	c.tape = nil

	if err := file.Deaccess(); err != nil {
		return env.tapeACPDone(req, tapeACPStatus(err)), 0
	}

	return env.tapeACPDone(req, ssNormal), 0
}

// tapeModify is IO$_MODIFY on a tape, which "returns success, but no
// action is performed" (the I/O manual, 1.2), once its attribute list
// has been read (Decision 8: user labels are SS$_BADATTRIB).
func tapeModify(env *Environment, req *ioRequest) (ioStatus, uint32) {
	if done, ok := env.tapeACPMount(req); !ok {
		return done, 0
	}

	if _, fail := env.writeAttributeList(req); fail != nil {
		return fail.iosb, fail.r0
	}

	return ioStatus{status: ssNormal}, 0
}

// tapeReadFile is IO$_READVBLK of the file accessed on req's channel: its
// next block into p1's p2 bytes, as tapeRead reads a block; the tape
// mark after the data SS$_ENDOFFILE.
func (env *Environment) tapeReadFile(req *ioRequest) (ioStatus, uint32) {
	addr, size := req.p[0], req.p[1]&0xFFFF
	if done, reject, over := tapeTransfer(size); over {
		return done, reject
	}

	file := req.channel.tape
	if file == nil {
		return ioStatus{status: ssFilNotAcc}, 0
	}

	if !env.accessible(addr, size, vm.AccessWrite) {
		return ioStatus{}, ssAccVio
	}

	r, err := file.Read(int(size))
	if err != nil {
		return env.tapeACPDone(req, tapeACPStatus(err)), 0
	}

	status := uint32(ssNormal)

	switch r.Outcome {
	case rms.TapeOK:
	case rms.TapeOverrun:
		status = ssDataOverrun
	case rms.TapeDataError:
		status = ssParity
	default:
		return env.tapeACPDone(req, tapeACPStatus(&rms.TapeError{Outcome: r.Outcome})), 0
	}

	if data := r.Data; len(data) > 0 {
		_ = env.mem.Store(env.cpu, addr, data[:min(len(data), int(size))])
	}

	done := env.tapeACPDone(req, status)
	done.count = uint16(r.Count)

	return done, 0
}

// tapeWriteFile is IO$_WRITEVBLK of the file accessed on req's channel:
// p1's p2 bytes as its next block, SS$_ENDOFTAPE at or past EOT
// (Decision 7: the ACP writes on past EOT as the driver does).
func (env *Environment) tapeWriteFile(req *ioRequest) (ioStatus, uint32) {
	addr, size := req.p[0], req.p[1]&0xFFFF
	if done, reject, over := tapeTransfer(size); over {
		return done, reject
	}

	file := req.channel.tape
	if file == nil {
		return ioStatus{status: ssFilNotAcc}, 0
	}

	if m, _ := env.Mounts.TapeMounted(req.channel.Device.Name); !m.Writable {
		return ioStatus{}, ssWritLckTape
	}

	if !env.accessible(addr, size, vm.AccessRead) {
		return ioStatus{}, ssAccVio
	}

	data, err := loadBytes(env, addr, int(size))
	if err != nil {
		return ioStatus{}, ssAccVio
	}

	r, err := file.Write([]byte(data))
	if err != nil {
		return env.tapeACPDone(req, tapeACPStatus(err)), 0
	}

	if st, refused := tapeRefusal(r.Outcome); refused {
		return env.tapeACPDone(req, st), 0
	}

	status := uint32(ssNormal)
	if env.Mounts.TapeUnit(req.channel.Device.Name).State().EOT {
		status = ssEndOfTape
	}

	done := env.tapeACPDone(req, status)
	done.count = uint16(r.Count)

	return done, 0
}

// labeledTape reports whether req's drive has a labeled volume mounted,
// whose virtual functions are the ACP's.
func (env *Environment) labeledTape(req *ioRequest) bool {
	if env.Mounts == nil {
		return false
	}

	m, mounted := env.Mounts.TapeMounted(req.channel.Device.Name)

	return mounted && m.Labeled()
}

// deaccessTape closes the tape file accessed on channel c, if any, as
// $DASSGN closes a disk's (deaccessChannel).
func (env *Environment) deaccessTape(c *channel) {
	if c.tape != nil {
		_ = c.tape.Deaccess()
		c.tape = nil
	}
}
