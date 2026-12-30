package rms

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/hfs"
	"github.com/tucats/ods2/ondisk"
	"github.com/tucats/ods2/volume"
)

// The files DCL's OPEN opens (docs/planning/PHASE-50 - DCL command procedures.md,
// subtask 17): what READ, WRITE, and CLOSE need of RMS, called from Go
// rather than through a FAB and a RAB in a process's memory.
//
// A DCL file on a volume is opened as $OPEN or $CREATE opens one, by the
// same code: name processing (the default type .DAT, logical names,
// search lists), the file's list of RMS openers and the file system's
// access (sharing.go), so a file DCL has open conflicts with a program's
// open of it as it would on VMS, and DISMOUNT sees it open. Its record
// stream is a FileHandle's (stream.go): READ is a sequential $GET, WRITE
// a $PUT, which must be at the end of the file (RMS$_NEF otherwise), and
// WRITE/UPDATE an $UPDATE of the record READ read last, the same length.
// An indexed file's READ, WRITE, and WRITE/UPDATE are the indexed record
// services themselves, called through a RAB of DCL's (dclkeyed.go).
//
// What the DCL Dictionary says of OPEN's files:
//
//   - /READ (the default) opens an existing file to read; /WRITE makes a
//     new file (the next version) to write, or with /READ opens an
//     existing one to read and write, at its start; /APPEND opens an
//     existing file to write at its end.
//   - /SHARE=READ lets others read the file, and /SHARE (or
//     /SHARE=WRITE) read and write it. The manual says that without
//     /SHARE others may read it, but VMS 7.3 kept every other opener out
//     of a file OPEN/WRITE had open, a /SHARE reader and TYPE too, while
//     two /SHARE=READ readers shared one (testdata/dcl50's F9): without
//     /SHARE the sharing is RMS's default, SHRGET for a reader and none
//     for a writer.
//   - Every open that writes may read and update too: VMS 7.3's READ of
//     a file OPEN/WRITE had just made was RMS$_EOF, not RMS$_FAC, and its
//     WRITE/UPDATE RMS$_CUR (F4, F5).
//   - A file OPEN makes has variable records with two bytes of fixed
//     control (VFC) and print-file carriage control (RAT=PRN), as VMS
//     7.3's DIRECTORY/FULL showed (F1). Each record's fixed control is
//     "one line feed before, a carriage return after" (01 8D:
//     unconfirmed, DUMP/RECORD didn't show it), and isn't part of a
//     record READ returns.
//
// A host file is lines of text, read and written as the host's text files
// are (recordfile.go's TextRecords): READ reads a line, WRITE adds one
// at the end, and WRITE/UPDATE writes a line of the same length over the
// one READ read. Host files have no versions: OPEN/WRITE replaces one.

// DCLAccess is how OPEN opens a file: its /READ, /WRITE, and /APPEND, and
// /SHARE, which lets other openers read the file (ShareRead) or read and
// write it (ShareWrite).
type DCLAccess struct {
	Read, Write, Append   bool
	ShareRead, ShareWrite bool

	// Variable makes a new volume file with variable-length records and
	// carriage-return carriage control (VAR, CR) rather than OPEN's VFC
	// print file: an image's own file for SYS$OUTPUT, as LIB$PUT_OUTPUT's
	// $CREATE makes one (corevms's outfile.go; the record attributes are
	// unconfirmed, the blocks used VMS 7.1's, testdata/tb70).
	Variable bool

	// MaxRecord, if not 0, is a Variable file's longest record (MRS), as
	// EDT's journal says 255 (edtfile.go).
	MaxRecord uint16

	// Command says the open is DCL's OPEN command's, whose writes extend a
	// sequential file by RMS's auto extend size (sequentialExtendSize);
	// another open's grow by just what each write needs (VMS 7.1 gave an
	// image's SYS$OUTPUT file of a line one block, testdata/tb70).
	Command bool

	// Locks are where an indexed file's records are locked as READ reads
	// them (dclkeyed.go); none without a Manager.
	Locks DCLLocks

	// Continued says the open goes on with a file that the same command
	// has just made: APPEND/NEW_VERSION's output, which is made from the
	// first input and then appended to. The making and the writes are
	// one revision, as they are on VMS, where the file stays open
	// between them (VMS 7.1's count was 1, testdata/sel139's A02 and
	// A03), so the close counts no revision of its own.
	Continued bool

	// FileQuota, if set, is asked before a file on a volume or a tape is
	// accessed: whether the process's job may have one more file open
	// (Context.FileQuota). DCL's OPEN command and a process's /OUTPUT
	// file set it; a utility that is Go, which opens its files without
	// RMS's services, doesn't.
	FileQuota func() uint32
}

// recordAttributes are the record attributes of a file the open makes
// (Variable).
func (a DCLAccess) recordAttributes() ondisk.RecAttr {
	if a.Variable {
		return ondisk.RecAttr{Format: ondisk.RecordFormatVariable, Attributes: ondisk.AttrImpliedCC, MaxRecordSize: a.MaxRecord}
	}

	return ondisk.RecAttr{Format: ondisk.RecordFormatVFC, Attributes: dclRatPrint, VfcSize: dclVFCSize}
}

// creates reports whether the open makes a new file: /WRITE without
// /READ.
func (a DCLAccess) creates() bool { return a.Write && !a.Read && !a.Append }

// Output reports whether the open is for output (OPENOUT's "as
// output"): only one that makes a file. VMS 7.3 reported an /APPEND or
// /READ/WRITE of a file that isn't there with OPENIN (F3).
func (a DCLAccess) Output() bool { return a.creates() }

// fac is the open's FAB$B_FAC: GET to read, and GET, PUT, and UPD for
// any open that writes (see the top of this file).
func (a DCLAccess) fac() byte {
	if a.Write || a.Append {
		return facGet | facPut | facUpd
	}

	return facGet
}

// FAC is the open's FAB$B_FAC (fac), which DCL gives the
// process-permanent file it makes of the open file.
func (a DCLAccess) FAC() byte { return a.fac() }

// shr is the open's FAB$B_SHR: GET for /SHARE=READ, GET, PUT, UPD, and
// DEL for /SHARE, and none without /SHARE (RMS's default).
func (a DCLAccess) shr() byte {
	switch {
	case a.ShareWrite:
		return shrGet | shrPut | shrUpd | shrDel
	case a.ShareRead:
		return shrGet
	}

	return 0
}

// DCLFileError is an OPEN that failed: Status is the RMS status, and STV
// its secondary status, if any; Name the file as name processing
// expanded it ("DUA0:[WORK]NOSUCH.DAT;"), or as it was given when it
// couldn't be expanded. VMS 7.3 showed SS$_NOSUCHFILE under RMS$_DNF,
// and nothing under RMS$_FNF (F3), so only RMS$_DNF has one.
type DCLFileError struct {
	Name   string
	Status uint32
	STV    uint32
}

// newDCLFileError returns the error for an OPEN of name that failed with
// RMS status sts.
func newDCLFileError(name string, sts uint32) *DCLFileError {
	e := &DCLFileError{Name: name, Status: sts}

	switch sts {
	case rmsDirNotFound:
		e.STV = ssNoSuchFile
	case rmsDeviceFull:
		e.STV = ssDeviceFull
	case rmsCreateFailed, rmsExtendFailed:
		// A file, or a record, its owner's disk quota refused.
		e.STV = ssExDiskQuota
	}

	return e
}

func (e *DCLFileError) Error() string {
	return fmt.Sprintf("rms: opening %s: status %%X%08X", e.Name, e.Status)
}

// DCLFile is a file DCL's OPEN has open: on a volume, a FileHandle, or on
// the host, an os.File.
type DCLFile struct {
	// Name is the file's full name: "DUA0:[WORK]DATA.DAT;3", or the host
	// path.
	Name string

	// Device is the volume's device name, "DUA0", "" for a host file:
	// the logical name OPEN defines is equated to its physical name.
	Device string

	// Concealed says the file was named through a concealed device, which
	// the logical name OPEN defines then is too (VMS 7.1: testdata/lnm91).
	Concealed bool

	ctx    *Context
	handle *FileHandle
	ifi    uint16

	host *hostDCLFile

	// index is the key of reference of READ's last /INDEX, 0 before one
	// (dclkeyed.go).
	index int
}

// OpenDCLFile opens the file at loc as DCL's OPEN does, with access a. A
// failure is a *DCLFileError.
func (s *Session) OpenDCLFile(loc FileLocation, a DCLAccess) (*DCLFile, error) {
	if loc.Host {
		return s.openHostDCLFile(loc.Name, a)
	}

	ctx := &Context{
		Mounts: s.Mounts, Logicals: s.Logicals, Session: s, Files: NewFileTable(nil),
		Locks: a.Locks.Manager, PID: a.Locks.PID, CanLock: a.Locks.CanLock,
		FileQuota: a.FileQuota,
	}

	fail := func(name string, sts uint32) (*DCLFile, error) {
		e := newDCLFileError(name, sts)

		// A file that the job's quota refused: the quota's status.
		if stv := ctx.failureSTV(sts); sts == rmsAccessFailed && stv != 0 {
			e.STV = stv
		}

		return nil, e
	}

	names, sts := ctx.expandName(nameInputs{Primary: loc.Name, Default: ".DAT"})
	if sts != 0 {
		return fail(strings.ToUpper(loc.Name), sts)
	}

	fac, shr := a.fac(), a.shr()

	var (
		handle *FileHandle
		ifi    uint16
		found  foundFile
		name   string
	)

	// A search list opens the first element's file that exists, as
	// $OPEN does; a new file goes in the first element's directory.
	for _, p := range names {
		name = p.String()

		if p.FNB&fnbWildcard != 0 {
			return fail(name, rmsWildcardError)
		}

		// A labeled tape's file is DCL's own on a tape (dcltape.go).
		if key, ok := ctx.tapeDevice(p); ok {
			f, sts := ctx.openDCLTape(p, key, a)
			if sts != 0 {
				return fail(name, sts)
			}

			return f, nil
		}

		if a.creates() {
			handle, found, sts = createDCLFile(ctx, fac, shr, a.recordAttributes(), p)
			if sts != 0 {
				return fail(name, sts)
			}

			ifi = ctx.Files.Alloc(handle)

			break
		}

		var err error

		ifi, found, sts, err = openOnVolume(ctx, fac, shr, p)
		if err != nil {
			return nil, err
		}

		if sts == 0 {
			handle, _ = ctx.Files.Lookup(ifi)

			break
		}

		if sts != rmsFileNotFound && sts != rmsDeviceNotReady && sts != rmsDirNotFound {
			break
		}
	}

	if handle == nil {
		return fail(name, sts)
	}

	// $DISPLAY through an indirect open of the file, when it is a
	// process-permanent one (AddDCLFile), shows its name and FID.
	if handle.Found == nil {
		handle.Found = &found
	}

	f := &DCLFile{
		Name: found.resultant().String(), Device: found.Device, ctx: ctx, handle: handle, ifi: ifi,
		Concealed: found.Parsed.FNB&fnbCnclDev != 0,
	}

	// A file that was there before OPEN opened it to write gets a new
	// revision date and number at its close, as $CLOSE gives one. VMS 7.1
	// counted each such OPEN of an indexed file (testdata/idx88's round 4:
	// D1.IDX's 5 after its $CREATE and four), and a file OPEN makes has
	// revision 1 (VMS 7.3, testdata/dcl50's F1), which the volume gives it.
	handle.reviseAtClose = !a.creates() && !a.Continued && fac&facPut != 0

	if sts := f.arm(fac, a.Append); sts != 0 {
		_ = f.Close()

		return fail(f.Name, sts)
	}

	// A sequential file DCL writes grows by RMS's auto extend size, all or
	// nothing (VMS 7.1's REST.DAT left a volume's last block free so).
	if a.Command && fac&facPut != 0 && !isIndexed(handle.File) && !isRelative(handle.File) {
		handle.File.ExtendQuantity = sequentialExtendSize(handle.File, dclMultiblockCount)
		handle.truncateAtClose = true
	}

	return f, nil
}

// String is the whole specification.
func (f fileName) String() string {
	return f.Dev + f.Dir + f.Name + f.Type + f.Ver
}

// arm connects f's record stream, as $CONNECT does (connect.go's
// armForFAC): at the first record, or with appending at the end of the
// file.
func (f *DCLFile) arm(fac byte, appending bool) uint32 {
	var rop uint32
	if appending {
		rop = ropEOF
	}

	// An indexed file opened to write may have its records deleted too
	// (READ/DELETE; dclkeyed.go).
	if isIndexed(f.handle.File) && fac&facPut != 0 {
		fac |= facDel
	}

	if sts := f.handle.arm(fac, rop); sts != 0 || !f.handle.indexedRecords() {
		return sts
	}

	return f.connectRAB(appending)
}

// dclVFCSize is how many bytes of fixed control a record of a file OPEN
// makes has.
const dclVFCSize = 2

// dclRecordControl is the fixed control Put gives a record of a file
// with two bytes of it: a line feed before the record, and a carriage
// return after it (see the top of this file).
var dclRecordControl = []byte{0x01, 0x8D}

// dclRatPrint is FAT$M_PRINTCC (RAT=PRN): print-file carriage control.
const dclRatPrint = ondisk.AttrPrintCC

// createDCLFile makes the new file OPEN/WRITE opens, as $CREATE makes one
// (create.go's createOnVolume): the next version, unless p names one, a
// sequential file of VFC records with print-file carriage control. It returns the file's handle, opened
// for access fac with sharing shr, and the file made, or the RMS status
// for why not.
func createDCLFile(ctx *Context, fac, shr byte, attr ondisk.RecAttr, p parsedName) (*FileHandle, foundFile, uint32) {
	var found foundFile

	spec := p.spec()

	vol, ok := ctx.lookupVolumeToOpen(spec.Device)
	if !ok {
		return nil, found, ctx.unmountedStatus(spec.Device)
	}

	if !ctx.Mounts.Writable(spec.Device) {
		return nil, found, rmsPrivilegeViolation
	}

	if spec.Name == "" && spec.Type == "" {
		return nil, found, rmsFileNameError
	}

	// The process must be able to look its way to the directory and make
	// a file there, as $CREATE checks (access.go): VMS 7.1's OPEN/WRITE
	// was refused with RMS$_PRV where a new version was (the probe's
	// Part B).
	creds := ctx.Identity()

	dir, err := resolveChecked(creds, vol, spec.Dirs)
	if errors.Is(err, ErrNoPrivilege) {
		return nil, found, ctx.denied()
	}

	if err != nil {
		return nil, found, rmsDirNotFound
	}

	name := specFileName(spec)

	version, ok := parseOpenVersion(spec.Version)
	if !ok {
		return nil, found, rmsInvalidVersion
	}

	if createAllowed(ctx.creator(ExplicitProfile{}), vol, dir, name, version) != nil {
		return nil, found, ctx.denied()
	}

	// The job needs one left of its open file limit.
	if sts := ctx.fileQuota(); sts != 0 {
		return nil, found, sts
	}

	if version == 0 {
		if version, err = dir.NextVersion(name); err != nil {
			return nil, found, rmsDeviceError
		}
	}

	bm, err := dir.Device.Bitmap()
	if err != nil {
		return nil, found, rmsDeviceError
	}

	ib, err := dir.Device.IndexBitmap()
	if err != nil {
		return nil, found, rmsDeviceError
	}

	profile, err := newFileProfile(ctx.creator(ExplicitProfile{}), vol, dir, name)
	if err != nil {
		return nil, found, rmsPrivilegeViolation
	}

	file, err := vol.CreateFileVersionWith(dir, name, version, attr, profile, bm, ib)
	if errors.Is(err, volume.ErrExists) {
		return nil, found, rmsFileExists
	}

	if DeviceFull(err) {
		return nil, found, rmsDeviceFull
	}

	if OverQuota(err) {
		return nil, found, rmsCreateFailed
	}

	if err == nil {
		err = retainNewFile(vol, file)
	}

	if err != nil {
		return nil, found, rmsDeviceError
	}

	mode := accessMode(fac, shr)

	a, err := vol.AccessFile(file, mode)
	if err != nil {
		return nil, found, rmsDeviceError
	}

	n, t := splitEntryName(name)
	found = foundFile{
		Parsed: p, Device: spec.Device, Dirs: spec.Dirs,
		Name: n, Type: t, Version: version,
		FID: file.Header.Fid, DID: dir.Header.Fid,
	}

	h := &FileHandle{
		File: file, Accessor: a, Mode: mode, Share: effectiveSharing(fac, shr), Writable: true, Access: fac,
		claim: ctx.Mounts.claimOpen(spec.Device, fileIDFrom(file.Header.Fid), fac, shr, ctx.PID),
	}

	return h, found, 0
}

// vfcSize is how many bytes of fixed control each of h's records has: 0
// unless its file is VFC.
func (h *FileHandle) vfcSize() int {
	attr := h.File.Header.RecordAttributes
	if attr.Format != ondisk.RecordFormatVFC {
		return 0
	}

	return int(attr.VfcSize)
}

// Get reads f's next record, as a sequential $GET does, without any fixed
// control it has, and returns it with RMS$_NORMAL, or nil and the status
// for why not: RMS$_EOF at the end of the file, RMS$_FAC for a file not
// opened to read.
func (f *DCLFile) Get() ([]byte, uint32) {
	if f.host != nil {
		return f.host.get()
	}

	if f.handle.IsTape() {
		return f.getTape()
	}

	if f.handle.indexedRecords() {
		return f.Read(DCLRead{})
	}

	return f.handle.getSequential(f.ctx)
}

// getSequential is DCLFile.Get for h, a volume file's stream, in ctx: the
// next record without its fixed control.
func (h *FileHandle) getSequential(ctx *Context) ([]byte, uint32) {
	s := &h.stream

	if h.Reader == nil || s.fac&facReads == 0 {
		s.lost()

		return nil, rmsFACNotAllowed
	}

	target := s.next
	if s.atEnd {
		target = h.endOfFile()
	}

	record, end, sts := h.recordAt(target)
	if sts != 0 {
		s.lost()

		if sts == rmsEOF {
			s.next = target
		}

		return nil, sts
	}

	h.readBuffer.touch(ctx, target)

	s.current, s.hasCurrent, s.afterFind = target, true, false
	s.next, s.atEnd = end, false

	if n := h.vfcSize(); len(record) >= n {
		record = record[n:]
	}

	return record, rmsNormal
}

// Put writes record at the end of f, as a $PUT does, with
// dclRecordControl as two bytes of fixed control (zeros for any other
// size), and returns RMS$_NORMAL or the status for why not:
// RMS$_FAC for a file not opened to write, RMS$_NEF when the stream isn't
// at the end of the file (a /READ/WRITE file READ hasn't read to its
// end), RMS$_FUL for a volume with no room for it, RMS$_RSZ for a record
// the file can't hold.
func (f *DCLFile) Put(record []byte) uint32 {
	if f.host != nil {
		return f.host.put(record)
	}

	if f.handle.IsTape() {
		return f.putTape(record)
	}

	if f.handle.indexedRecords() {
		return f.putIndexed(record)
	}

	return f.handle.putSequential(f.ctx, record)
}

// putSequential is DCLFile.Put for h, a volume file's stream, in ctx: the
// record at the end of the file, with DCL's fixed control.
func (h *FileHandle) putSequential(ctx *Context, record []byte) uint32 {
	s := &h.stream

	if h.Writer == nil {
		s.lost()

		return rmsFACNotAllowed
	}

	if !h.atEndOfFile() {
		s.lost()

		return rmsNotAtEOF
	}

	h.wrote(ctx, h.endOfFile())

	control := make([]byte, h.vfcSize())
	if len(control) == len(dclRecordControl) {
		copy(control, dclRecordControl)
	}

	// A volume with no room for the record is RMS$_FUL, as VMS 7.1's WRITE
	// said it (testdata/err113's FULL).
	if err := h.Writer.Put(append(control, record...)); err != nil {
		if DeviceFull(err) {
			return rmsDeviceFull
		}

		// A record whose block its owner's disk quota refused isn't
		// written: RMS$_EXT over SS$_EXDISKQUOTA, as VMS 7.1's WRITE said
		// it (testdata/dq164).
		if OverQuota(err) {
			return rmsExtendFailed
		}

		return rmsRecordTooBig
	}

	h.noteLongest(len(record))

	s.lost()
	s.atEnd = true

	return rmsNormal
}

// Update writes record over the record Get read last, as an $UPDATE does
// (recordops.go's SysUpdate), keeping its fixed control, and returns
// RMS$_NORMAL or the status for why not: RMS$_FAC for a file not opened
// to read and write, RMS$_CUR with no record read, RMS$_RSZ for a record
// of another length (a stream file's may differ, as $UPDATE's may).
func (f *DCLFile) Update(record []byte) uint32 {
	if f.host != nil {
		return f.host.update(record)
	}

	// A tape file's records can't be written over: RMS$_CUR, as VMS
	// 7.1's $UPDATE of one said (testdata/rms200's R04).
	if f.handle.IsTape() {
		return rmsNoCurrent
	}

	if f.handle.indexedRecords() {
		return f.updateIndexed(record)
	}

	h := f.handle
	s := &h.stream

	switch {
	case s.fac&facUpd == 0 || h.Reader == nil:
		s.lost()

		return rmsFACNotAllowed
	case !s.hasCurrent:
		return rmsNoCurrent
	}

	old, _, sts := h.recordAt(s.current)
	if sts != 0 {
		s.lost()

		return rmsNoCurrent
	}

	n := h.vfcSize()
	data := append(bytes.Clone(old[:min(n, len(old))]), record...)

	terminator, stream := streamTerminator(h.File)
	if len(data) != len(old) {
		if !stream {
			s.lost()

			return rmsRecordTooBig
		}

		data = append(data, terminator...)
		if s.current+int64(len(data)) > h.endOfFile() {
			s.lost()

			return rmsRecordTooBig
		}
	}

	h.wrote(f.ctx, s.current)

	if err := h.writeInPlace(s.current+recordFraming(h.File), data); err != nil {
		s.lost()

		return rmsDeviceError
	}

	s.lost()

	return rmsNormal
}

// Close closes f, as $CLOSE does: what it wrote goes to the volume, and
// it leaves the file's openers.
func (f *DCLFile) Close() error {
	if f.host != nil {
		return f.host.file.Close()
	}

	defer f.ctx.Files.Release(f.ifi)

	if f.handle.IsTape() {
		err, _ := f.ctx.closeTape(f.handle, 0)

		return err
	}

	err := closeVolumeFile(f.handle, f.handle.closeRevision)

	// The last file of a volume marked for dismount closed: the volume
	// goes now (marked.go).
	f.ctx.Mounts.DismountMarked()

	return err
}

// hostDCLFile is a host file DCL has open: lines of text, through the host
// file layer (internal/hfs), one of the file's openers among programs' and
// commands'. current is the offset and length of the line Get read last.
type hostDCLFile struct {
	file *hfs.File

	readable, writable, updatable bool

	current       int64
	currentLength int
	hasCurrent    bool
	atEnd         bool
}

// openHostDCLFile opens the host file at path as OPEN does with access a:
// /WRITE alone makes it (or empties one that is there), /APPEND and
// /READ/WRITE need it to exist. Every open that writes may read, and
// /APPEND starts at the end of the file. The open asks the file's other
// openers for its access and lets them do what its /SHARE says, as a
// volume file's does: a conflict is RMS$_FLK.
func (s *Session) openHostDCLFile(path string, a DCLAccess) (*DCLFile, error) {
	// The job needs one left of its open file limit (DCLAccess.FileQuota).
	if a.FileQuota != nil {
		if stv := a.FileQuota(); stv != 0 {
			return nil, &DCLFileError{Name: QuoteHost(path), Status: rmsAccessFailed, STV: stv}
		}
	}

	fac := a.fac()

	mode := hfs.ModeRead

	switch {
	case a.creates():
		mode = hfs.ModeWrite
	case a.Write || a.Append:
		mode = hfs.ModeUpdate
	}

	// A new file is written in place, as DCL's WRITEs go: others see each
	// line as it's written, and it's there from the open.
	opts := hfs.Options{Direct: true, Share: hfs.Ops(sharingOps(fac, a.shr())), ShareGiven: true}

	ctx := s.hostContext()
	ctx.Fallback = nil

	// A failure names the file by its path in quotes, as every message
	// names a host file (docs/planning/PHASE-157 - normalized
	// messages.md, D.3).
	file, err := ctx.Open(path, mode, opts)
	if err != nil {
		return nil, newDCLFileError(QuoteHost(path), hfs.Status(err))
	}

	h := &hostDCLFile{file: file, readable: fac&facGet != 0, writable: fac&facPut != 0, updatable: fac&facUpd != 0}

	// A new file is empty: its start is its end.
	h.atEnd = a.creates()

	if a.Append {
		size, err := file.Size()
		if err == nil {
			err = file.SetPosition(size)
		}

		if err != nil {
			_ = file.Close()

			return nil, newDCLFileError(QuoteHost(path), rmsDeviceError)
		}

		h.atEnd = true
	}

	return &DCLFile{Name: path, host: h}, nil
}

func (h *hostDCLFile) get() ([]byte, uint32) {
	if !h.readable {
		h.hasCurrent = false

		return nil, rmsFACNotAllowed
	}

	at := h.file.Position()

	line, err := h.file.GetRecord()
	if err != nil {
		h.hasCurrent = false
		h.atEnd = true

		if hfs.Status(err) == hfs.StatusEOF {
			return nil, rmsEOF
		}

		return nil, rmsDeviceError
	}

	h.current, h.currentLength, h.hasCurrent = at, len(line), true
	h.atEnd = false

	return line, rmsNormal
}

// put adds record at the end of the file: for a file also opened to
// read, only once Get has reached the end (RMS$_NEF otherwise).
func (h *hostDCLFile) put(record []byte) uint32 {
	if !h.writable {
		h.hasCurrent = false

		return rmsFACNotAllowed
	}

	h.hasCurrent = false

	if h.readable && !h.atEnd {
		return rmsNotAtEOF
	}

	size, err := h.file.Size()
	if err == nil {
		err = h.file.SetPosition(size)
	}

	if err == nil {
		err = h.file.PutRecord(record)
	}

	if err != nil {
		return rmsDeviceError
	}

	return rmsNormal
}

// update writes record over the line Get read last, which must be its
// length.
func (h *hostDCLFile) update(record []byte) uint32 {
	switch {
	case !h.updatable:
		h.hasCurrent = false

		return rmsFACNotAllowed
	case !h.hasCurrent:
		return rmsNoCurrent
	case len(record) != h.currentLength:
		h.hasCurrent = false

		return rmsRecordTooBig
	}

	h.hasCurrent = false

	// Over the line, and back to where the next Get reads.
	next := h.file.Position()

	err := h.file.SetPosition(h.current)
	if err == nil {
		err = h.file.Write(record)
	}

	if err == nil {
		err = h.file.SetPosition(next)
	}

	if err != nil {
		return rmsDeviceError
	}

	return rmsNormal
}
