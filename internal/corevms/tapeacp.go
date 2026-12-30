package corevms

import (
	"errors"

	"github.com/tucats/govax/internal/ansilabel"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vm"
	"github.com/tucats/govax/internal/vmsdef"
)

// The tape ACP's functions (docs/planning/PHASE-199 - ANSI tape
// volumes.md, subtasks 4 and 7): $QIO's file functions on a channel to a
// tape drive whose tape is mounted as a labeled volume. The I/O User's
// Reference Manual's chapter 1 gives them, with the same arguments as a
// disk's (diskdriver.go), and VMS 7.1's on simh the rules the manual
// leaves out (testdata/ans199):
//
//	p1  the FIB's descriptor          p2  the file name's descriptor
//	p3  a word for the result name's length
//	p4  the result name's descriptor  p5  an attribute list
//
//   - IO$_CREATE (with IO$M_CREATE) writes a new file's header labels:
//     at the end of the volume, at its beginning with FIB$V_REWIND in
//     FIB$L_ACCTL (what was on the tape overwritten), or at the current
//     position with FIB$V_CURPOS. The name needs a version
//     (SS$_BADFILEVER). p5's record attributes make its HDR2 and HDR3,
//     and its expiration date its HDR1's. With IO$M_ACCESS the file is
//     opened for writing, which needs FIB$M_WRITE (SS$_BADPARAM
//     without); without it the file is closed, empty. Without
//     IO$M_CREATE nothing happens.
//   - IO$_ACCESS looks a file up: by name when the FIB's directory ID
//     (FIB$W_DID) is nonzero, by the FIB's file ID when it is 0, a name
//     then being SS$_BADPARAM. A lookup by name starts at the current
//     position, or the beginning with FIB$V_REWIND; wildcards need
//     FIB$V_WILD in FIB$W_NMCTL, a lookup that goes on FIB$L_WCC
//     nonzero, which the ACP leaves 1 (0 at SS$_NOMOREFILES). A lookup
//     by ID goes forward from the current position, or over the whole
//     tape with FIB$M_FINDFID. The file ID goes in the FIB, and with a
//     directory ID the name and version found through p3 and p4; p5's
//     attributes are read. With IO$M_ACCESS the file is opened, for
//     writing with FIB$M_WRITE (at its beginning with FIB$V_UPDATE,
//     else after its end); with IO$M_CREATE a name not found is
//     created, SS$_CREATED, its attributes not read.
//   - IO$_READVBLK and IO$_WRITEVBLK read and write the file's next
//     block (p3, a disk's block number, is ignored).
//   - IO$_DEACCESS closes the file, writing its trailer labels if it was
//     written, and leaves the file ID in the FIB with its relative
//     volume number 0. It needs the FIB (SS$_INSFARG without).
//   - IO$_MODIFY "returns success, but no action is performed," but for
//     clearing the FIB's file ID and directory ID.
//
// The file is rms's (rms.TapeFile); one file is accessed on a volume at a
// time. A tape mounted foreign has no ACP: its file functions fail with
// SS$_ILLIOFUNC (unconfirmed), and a tape not mounted SS$_DEVNOTMOUNT,
// both in R0, as are SS$_FILALRACC for an access with a file accessed,
// SS$_FILNOTACC for a read, write, or deaccess without one, and
// SS$_NOPRIV for a read of a file being written or a write of one open
// for reading. The ACP's functions leave the IOSB's second longword 0.

// FIB bits the tape ACP reads ($FIBDEF): FIB$L_ACCTL's REWIND, CURPOS,
// and UPDATE, and FIB$W_NMCTL's WILD and FINDFID.
var (
	fibMRewind  = vmsdef.Symbols["FIB$M_REWIND"]
	fibMCurPos  = vmsdef.Symbols["FIB$M_CURPOS"]
	fibMUpdate  = vmsdef.Symbols["FIB$M_UPDATE"]
	fibMWild    = vmsdef.Symbols["FIB$M_WILD"]
	fibMFindFID = vmsdef.Symbols["FIB$M_FINDFID"]
)

// The statuses the tape ACP gives that this package names nowhere else.
var (
	ssFilNotExp   = vmsdef.Symbols["SS$_FILNOTEXP"]
	ssNoSuchFil   = vmsdef.Symbols["SS$_NOSUCHFILE"]
	ssNoMoreFiles = vmsdef.Symbols["SS$_NOMOREFILES"]
	ssBegOfFile   = vmsdef.Symbols["SS$_BEGOFFILE"]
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
	case errors.Is(err, rms.ErrTapeNoMoreFiles):
		return ssNoMoreFiles
	case errors.Is(err, rms.ErrTapeFileAccessed):
		return ssFilAlrAcc
	case errors.Is(err, rms.ErrTapeBeginningOfFile):
		return ssBegOfFile
	case errors.Is(err, rms.ErrTapeBadAttributes):
		return vmsdef.Symbols["SS$_BADATTRIB"]
	case errors.As(err, &te):
		if st, refused := tapeRefusal(te.Outcome); refused {
			return st
		}

		return ssParity
	}

	return acpStatus(err)
}

// tapeACPMount checks that req's drive has a labeled volume mounted:
// the $QIO's failure otherwise, in R0 as VMS 7.1 gave it
// (testdata/ans199's S01): SS$_DEVNOTMOUNT, or SS$_ILLIOFUNC for a tape
// mounted foreign (unconfirmed). 0 when it has.
func (env *Environment) tapeACPMount(req *ioRequest) uint32 {
	if env.Mounts == nil {
		return ssDevNotMnt
	}

	m, mounted := env.Mounts.TapeMounted(req.channel.Device.Name)

	switch {
	case !mounted:
		return ssDevNotMnt
	case m.Foreign:
		return ssIllIoFunc
	}

	return 0
}

// tapeToday is the system's date, as a tape label keeps it.
func (env *Environment) tapeToday() ansilabel.Date {
	return ansilabel.DateOf(vmsdef.GoTime(env.System.now()))
}

// tapeACPDone completes an ACP function: the device's record brought up
// to date with the unit (the tape moved), and status, the IOSB's second
// longword 0, as VMS 7.1's ACP left it (testdata/ans199).
func (env *Environment) tapeACPDone(req *ioRequest, status uint32) ioStatus {
	d := req.channel.Device
	updateTapeDevice(d, env.Mounts.TapeUnit(d.Name).State())

	return ioStatus{status: status}
}

// tapeTransferDone completes a read or write of a file: as tapeACPDone,
// the IOSB's second longword the drive's characteristics, as a foreign
// tape's transfers give them.
func (env *Environment) tapeTransferDone(req *ioRequest, status uint32) ioStatus {
	done := env.tapeACPDone(req, status)
	done.info = req.channel.Device.DevDepend

	return done
}

// tapeACPAccess is IO$_ACCESS on a tape (this file's comment).
func tapeACPAccess(env *Environment, req *ioRequest) (ioStatus, uint32) {
	if req.modified(ioModDelete) {
		return ioStatus{}, ssIllIoFunc
	}

	if r0 := env.tapeACPMount(req); r0 != 0 {
		return ioStatus{}, r0
	}

	f, ok := env.readFIB(req.p[0])
	if !ok {
		return ioStatus{}, ssAccVio
	}

	// A code the tape doesn't give is SS$_BADATTRIB once the file has
	// been looked up, its ID and name returned (VMS 7.1, ans199's A05).
	attrs, st := env.readAttributeListFrom(req.p[4], false, tapeAttributes)
	if st == ssAccVio {
		return ioStatus{}, ssAccVio
	}

	c := req.channel
	open := req.modified(ioModAccess)

	if open && c.tape != nil {
		return ioStatus{}, ssFilAlrAcc
	}

	name, ok := env.diskFileName(req)
	if !ok {
		return ioStatus{}, ssAccVio
	}

	byName := f.did != (rms.FileID{})

	if !byName && (name != "" || f.fid == (rms.FileID{})) {
		return env.tapeACPDone(req, ssBadParam), 0
	}

	device := c.Device.Name
	look := rms.TapeLookup{
		ByID: !byName, Name: name, ID: f.fid, FindFID: f.nmctl&fibMFindFID != 0,
		Rewind: f.acctl&fibMRewind != 0, Wild: f.nmctl&fibMWild != 0, Context: int(f.wcc),
	}

	// A lookup without wildcards ends a wildcard lookup's context, as
	// VMS 7.1 left FIB$L_WCC 0 after one (ans199's A04).
	if !look.Wild {
		env.storeFIBLong(f, fibWCC, 0)
	}

	status := uint32(ssNormal)
	created := false

	info, err := env.Mounts.TapeACPLookup(device, look)
	if errors.Is(err, rms.ErrACPNoSuchFile) && req.modified(ioModCreate) && name != "" {
		// VMS 7.1 wrote such a file's labels with no dates and its
		// record attributes zero (ans199's A08's H.DAT).
		create := rms.TapeCreate{Name: name, RecordAttributes: true}

		file, made, cerr := env.Mounts.TapeACPCreate(device, create, open)
		if cerr != nil {
			return env.tapeACPDone(req, tapeACPStatus(cerr)), 0
		}

		c.tape, info, err, status, created = file, made, nil, ssCreated, true
		open = false // accessed already, if it was asked for
	}

	if errors.Is(err, rms.ErrTapeNoMoreFiles) {
		env.storeFID(f, fibFID, rms.FileID{})
		env.storeFIBLong(f, fibWCC, 0)
	}

	if err != nil {
		return env.tapeACPDone(req, tapeACPStatus(err)), 0
	}

	env.storeFID(f, fibFID, info.ID)

	if look.Wild {
		env.storeFIBLong(f, fibWCC, 1)
	}

	if byName && !env.storeResultName(req, info.Spec) {
		return ioStatus{}, ssAccVio
	}

	if open {
		// A file accessed on the channel is one of the job's open files.
		if st := env.chargeFile("SYS$QIO"); st != 0 {
			return env.tapeACPDone(req, st), 0
		}

		a := rms.TapeAccess{Write: f.acctl&fibMWrite != 0, Update: f.acctl&fibMUpdate != 0, Today: env.tapeToday()}

		file, err := env.Mounts.TapeACPAccess(device, info, a)
		if err != nil {
			return env.tapeACPDone(req, tapeACPStatus(err)), 0
		}

		c.tape = file
	}

	if st == ssBadAttrib {
		return env.tapeACPDone(req, ssBadAttrib), 0
	}

	if len(attrs) > 0 && !created {
		var values rms.ACPAttributes

		if c.tape != nil {
			values = c.tape.Attributes()
		} else if values, err = env.Mounts.TapeACPAttributes(device, info); err != nil {
			return env.tapeACPDone(req, tapeACPStatus(err)), 0
		}

		values.Owner = c.Device.OwnUIC
		env.storeAttributes(attrs, &values)
	}

	return env.tapeACPDone(req, status), 0
}

// tapeCreate is IO$_CREATE on a tape (this file's comment).
func tapeCreate(env *Environment, req *ioRequest) (ioStatus, uint32) {
	if req.modified(ioModDelete) {
		return ioStatus{}, ssIllIoFunc
	}

	if r0 := env.tapeACPMount(req); r0 != 0 {
		return ioStatus{}, r0
	}

	f, ok := env.readFIB(req.p[0])
	if !ok {
		return ioStatus{}, ssAccVio
	}

	if !req.modified(ioModCreate) {
		return env.tapeACPDone(req, ssNormal), 0
	}

	c := req.channel
	open := req.modified(ioModAccess)

	if open && c.tape != nil {
		return ioStatus{}, ssFilAlrAcc
	}

	// A file created open is open for writing: VMS 7.1 refused
	// IO$M_ACCESS without FIB$M_WRITE (ans199's B01).
	if open && f.acctl&fibMWrite == 0 {
		return env.tapeACPDone(req, ssBadParam), 0
	}

	name, ok := env.diskFileName(req)
	if !ok {
		return ioStatus{}, ssAccVio
	}

	attrs, st := env.readAttributeListFrom(req.p[4], true, tapeAttributes)

	switch st {
	case ssAccVio:
		return ioStatus{}, ssAccVio
	case ssBadAttrib:
		return env.tapeACPDone(req, ssBadAttrib), 0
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

	for _, e := range attrs {
		create.RecordAttributes = create.RecordAttributes || e.code == atrCode("ATR$C_RECATTR")
		create.Expiration = create.Expiration || e.code == atrCode("ATR$C_EXPDATE")
	}

	byName := f.did != (rms.FileID{})

	// The new file is accessed on the channel: one of the job's open
	// files.
	if open {
		if st := env.chargeFile("SYS$QIO"); st != 0 {
			return env.tapeACPDone(req, st), 0
		}
	}

	file, info, err := env.Mounts.TapeACPCreate(c.Device.Name, create, open)
	if err != nil {
		// VMS 7.1 gave the name of a file it couldn't write for a volume
		// mounted /NOWRITE (ans199's A11).
		if errors.Is(err, rms.ErrACPWriteLocked) && byName {
			if spec, perr := ansilabel.ParseFileSpec(name); perr == nil {
				_ = env.storeResultName(req, ansilabel.SpecOf(spec.Name, max(spec.Version, 1)))
			}
		}

		return env.tapeACPDone(req, tapeACPStatus(err)), 0
	}

	c.tape = file
	env.storeFID(f, fibFID, info.ID)

	if byName && !env.storeResultName(req, info.Spec) {
		return ioStatus{}, ssAccVio
	}

	return env.tapeACPDone(req, ssNormal), 0
}

// tapeDeaccess is IO$_DEACCESS on a tape: the channel's file closed,
// its trailer labels written if it was written, and its file ID left in
// the FIB, the relative volume number 0, as VMS 7.1 left it (ans199's
// A06). p5's attributes change nothing on a tape (unconfirmed).
func tapeDeaccess(env *Environment, req *ioRequest) (ioStatus, uint32) {
	c := req.channel
	if c.tape == nil {
		return ioStatus{}, ssFilNotAcc
	}

	f, ok := env.readFIB(req.p[0])
	if !ok {
		return env.tapeACPDone(req, ssInsfArg), 0
	}

	if _, fail := env.writeAttributeList(req); fail != nil {
		return fail.iosb, fail.r0
	}

	file := c.tape
	c.tape = nil

	if err := file.Deaccess(); err != nil {
		return env.tapeACPDone(req, tapeACPStatus(err)), 0
	}

	id := file.Info().ID
	id.Rvn = 0
	env.storeFID(f, fibFID, id)

	return env.tapeACPDone(req, ssNormal), 0
}

// tapeModify is IO$_MODIFY on a tape, which "returns success, but no
// action is performed" (the I/O manual, 1.2), once its attribute list
// has been read (Decision 8: user labels are SS$_BADATTRIB), but for the
// FIB's file ID and directory ID, which VMS 7.1 cleared (ans199's A06).
func tapeModify(env *Environment, req *ioRequest) (ioStatus, uint32) {
	if r0 := env.tapeACPMount(req); r0 != 0 {
		return ioStatus{}, r0
	}

	if _, fail := env.writeAttributeList(req); fail != nil {
		return fail.iosb, fail.r0
	}

	if f, ok := env.readFIB(req.p[0]); ok {
		env.storeFID(f, fibFID, rms.FileID{})
		env.storeFID(f, fibDID, rms.FileID{})
	}

	return env.tapeACPDone(req, ssNormal), 0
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
		return ioStatus{}, ssFilNotAcc
	}

	if !env.accessible(addr, size, vm.AccessWrite) {
		return ioStatus{}, ssAccVio
	}

	r, err := file.Read(int(size))

	switch {
	case errors.Is(err, rms.ErrTapeFileWriting):
		return ioStatus{}, ssNoPriv
	case err != nil:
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

	done := env.tapeTransferDone(req, status)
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
		return ioStatus{}, ssFilNotAcc
	}

	if !file.Writing() {
		return ioStatus{}, ssNoPriv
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

	done := env.tapeTransferDone(req, status)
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
