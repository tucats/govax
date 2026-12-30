package rms

import (
	"bytes"
	"encoding/binary"
	"errors"
	"strconv"
	"strings"

	"github.com/tucats/ods2/ondisk"
	"github.com/tucats/ods2/vmstime"
)

// A program's RMS on a labeled tape (docs/planning/PHASE-200 - RMS and
// DCL on tape.md, subtask 6). A name whose device is a tape mounted as a
// labeled volume is a file on that tape: $CREATE writes a new file at
// the end of the volume (or at the start, FOP RWO, or where the tape
// is, FOP POS), $OPEN finds one by its name, from where the tape is,
// and the record services read or write it a record at a time through
// a TapeStream, block I/O ($READ, $WRITE) a block at a time. What a
// sequential file on a tape can't do (update, delete, truncate, extend)
// is refused with VMS's statuses. The rules are VMS 7.1's, from
// testdata/rms200's R cases (the phase doc's "The R cases").

// tapeRecords is a tape file a program has open: the FileHandle's tape.
type tapeRecords struct {
	// device is the drive's mount table key ("MUA1"), and name the file
	// as the NAM's resultant string names it ("MUA1:[]A.DAT;1").
	device string

	// file is the ACP's access of the file, and stream its records.
	file   *TapeFile
	stream *TapeStream

	// attributes are the file's attributes as the ACP reports them (its
	// labels', FAB$V_BLK set).
	attributes ACPAttributes

	// write says the file was created or opened to be written; created
	// that $CREATE made it. A file opened to be written is at its end: a
	// $GET finds nothing more.
	write, created bool

	// eof says a $GET has reached the file's end.
	eof bool

	// found is the record a $FIND found, which the next $GET returns
	// (the RMS manual's $GET after $FIND; VMS 7.1's R01), and hasFound
	// says there is one.
	found    []byte
	hasFound bool

	// createdAt is the time a $CREATE made the file, which its XABDAT
	// reports until it is closed (RMS200's CDT and RDT).
	createdAt uint64

	// owner is the file's owner as XABPRO gives it.
	owner uint32
}

// IsTape reports whether h is a file on a labeled tape.
func (h *FileHandle) IsTape() bool { return h.tape != nil }

// DeviceCharacterizer is what a DeviceOpener may also answer: a
// device's DEVCHAR, as $GETDVI gives it (a tape file's FAB$L_DEV).
type DeviceCharacterizer interface {
	DeviceCharacteristics(device string) (uint32, bool)
}

// tapeDevChar is a mounted labeled tape's DEVCHAR where the device table
// can't be asked: VMS 7.1's MUA1: (RMS200's DEV and SDC).
const tapeDevChar = 0x0CCC4038

// tapeDevice reports whether p names a file on a tape mounted as a
// labeled volume, and if so the drive's mount table key.
func (ctx *Context) tapeDevice(p parsedName) (string, bool) {
	if ctx.Session == nil || ctx.Session.Mounts == nil || p.Lookup == "" {
		return "", false
	}

	key := normalizeDeviceName(p.Lookup)

	// Another job's private tape isn't found: the name goes on to the
	// volume lookup, whose refusal is RMS$_DNR (lookupVolume).
	m, ok := ctx.Session.lookupTape(key)
	if !ok || !m.Labeled() {
		return "", false
	}

	return key, true
}

// tapeNameOf is p as a TapeName: its device, name, type, and version.
func tapeNameOf(p parsedName, key string) TapeName {
	n := TapeName{
		Device:     key,
		Shown:      strings.ToUpper(strings.TrimSuffix(p.Dev, ":")) + ":",
		Name:       strings.ToUpper(p.Name),
		Type:       strings.ToUpper(strings.TrimPrefix(p.Type, ".")),
		HasVersion: p.Ver != "",
		Dir:        "[]",
	}

	if n.HasVersion {
		n.Version = p.Ver[1:]
	}

	return n
}

// tapeDevChar is the DEVCHAR of the tape drive key.
func (ctx *Context) tapeDevChar(key string) uint32 {
	if c, ok := ctx.Devices.(DeviceCharacterizer); ok {
		if v, found := c.DeviceCharacteristics(key); found {
			return v
		}
	}

	return tapeDevChar
}

// The largest block a tape file may have, and the smallest: MOUNT
// /BLOCKSIZE's range (the DCL Dictionary), which FAB$W_BLS is held to
// (RMS200: 10 gave 20, 65535 was refused).
const (
	tapeMinBlock = 20
	tapeMaxBlock = 65532
)

// tapeBlockSize is a new file's block size for FAB$W_BLS bls on a
// volume mounted with blocks of mounted bytes: the mount's for 0, else
// bls rounded up to a multiple of 4 and at least tapeMinBlock (VMS 7.1:
// 38 gave 40, 10 gave 20; whether the multiple is 4 or 8 the probe
// doesn't say, unconfirmed). ok is false for one past tapeMaxBlock
// (65535 was RMS$_CRE over SS$_BADATTRIB).
func tapeBlockSize(bls uint16, mounted uint32) (int, bool) {
	if bls == 0 {
		return int(mounted), true
	}

	n := max((int(bls)+3)&^3, tapeMinBlock)

	return n, n <= tapeMaxBlock
}

// tapeFAT is a new tape file's record attributes ($FATDEF) for the
// FAB's record format, attributes, largest record, and fixed control
// size: a fixed file's record size its MRS, a variable one's 0 (RMS
// writes no longest record on a tape: RMS200's files said LRL 0), the
// largest record MRS, and a VFC file's control FSZ (2 for 0).
func tapeFAT(rfm, rat byte, mrs uint16, fsz byte) [32]byte {
	var fat [32]byte

	fat[0], fat[1] = rfm&0x0F, rat&^fatNoSpan

	if ondisk.RecordFormat(rfm) == ondisk.RecordFormatFixed {
		binary.LittleEndian.PutUint16(fat[2:], mrs)
	}

	if ondisk.RecordFormat(rfm) == ondisk.RecordFormatVFC {
		if fsz == 0 {
			fsz = 2
		}

		fat[15] = fsz
	}

	binary.LittleEndian.PutUint16(fat[16:], mrs)

	// The end of file block 1, as RMS sets a tape file's (VMS 7.1's
	// HDR3s, testdata/rms200's rms.tap; tapeFileAttributes).
	fat[10] = 1

	return fat
}

// tapeACPStatus is the RMS status, and its STV, of err, an ACP function
// that failed on a tape for $CREATE or $OPEN.
func tapeACPStatus(err error) (uint32, uint32) {
	switch {
	case errors.Is(err, ErrTapeVolumeAborted):
		// VMS 7.1's DIRECTORY after a REMOUNT aborted: "-RMS-E-FND, ACP
		// file or directory lookup failed", "-SYSTEM-F-ABORT, abort"
		// (testdata/rms200b's third run).
		return rmsACPLookupFailed, ssAbort
	case errors.Is(err, ErrTapeBadAttributes):
		return rmsCreateFailed, ssBadAttrib
	case errors.Is(err, ErrACPWriteLocked):
		return rmsWriteLocked, 0
	case errors.Is(err, ErrACPNoSuchFile):
		return rmsFileNotFound, ssNoSuchFile
	case errors.Is(err, ErrTapeNotExpired):
		return rmsCreateFailed, vmsConst("SS$_FILNOTEXP")
	case errors.Is(err, ErrTapeBadName):
		return rmsCreateFailed, vmsConst("SS$_BADFILENAME")
	}

	return tapeErrorStatus(err), 0
}

// onVolume runs op, and again each time it needs another volume of a
// tape set and AwaitTapeVolume has the volume there (a switch is a
// retry: op has done nothing its caller sees). It returns op's last
// error, or the wait's failure (a *TapeVolumeFailure); wait is non-nil
// when the process waits for the operators: the service returns it, and
// is called again when the wait ends. Without AwaitTapeVolume (a
// command's own path), the need is op's failure.
func (ctx *Context) onVolume(op func() error) (err, wait error) {
	for {
		err = op()

		need := AsTapeVolumeNeeded(err)
		if need == nil || ctx == nil || ctx.AwaitTapeVolume == nil {
			return err, nil
		}

		aerr := ctx.AwaitTapeVolume(need)

		var failure *TapeVolumeFailure

		switch {
		case aerr == nil:
			continue
		case errors.As(aerr, &failure):
			return failure, nil
		default:
			return nil, aerr
		}
	}
}

// The FOP options of a tape file: rewind before a create (RWO), create
// where the tape is (POS), rewind at the close (RWC).
var (
	fopRWO = vmsConst("FAB$M_RWO")
	fopPOS = vmsConst("FAB$M_POS")
	fopRWC = vmsConst("FAB$M_RWC")
)

// ssDataOverrun is a $READ's STV for a block longer than the buffer
// (RMS200's R05).
var ssDataOverrun = vmsConst("SS$_DATAOVERUN")

// createTape is $CREATE of p, a file on the labeled tape key: the file
// written at the end of the volume, at its start for FOP RWO, or where
// the tape is for FOP POS, each ending the volume after it; FOP CIF
// opens a file of the name that is there instead. Its FAB, NAM, and
// XABs report it as VMS 7.1's did (the phase doc's "The R cases").
func (ctx *Context) createTape(fab, nam uint32, p parsedName, key string, fac byte, fop uint32, chain []xabEntry) (uint32, error) {
	m, _ := ctx.Session.lookupTape(key)
	n := tapeNameOf(p, key)

	org, err := ctx.loadByte(fab + fabORG)
	if err != nil {
		return 0, err
	}

	// A tape holds sequential files only (VMS 7.1: RMS$_DEV for ORG REL
	// and IDX, R04).
	if org != 0 {
		return fabStatus(ctx, fab, rmsDeviceError, 0)
	}

	if fop&fopCIF != 0 {
		var files []TapeEntry

		err, wait := ctx.onVolume(func() (err error) {
			files, err = ctx.Session.TapeFiles(n)

			return err
		})
		if wait != nil {
			return 0, wait
		}

		if err == nil && len(files) > 0 {
			return ctx.openTapeFile(fab, nam, p, n, files[0], fac, chain, rmsNormal)
		}
	}

	rfm, err := ctx.loadByte(fab + fabRFM)
	if err != nil {
		return 0, err
	}

	rat, err := ctx.loadByte(fab + fabRAT)
	if err != nil {
		return 0, err
	}

	mrs, err := ctx.loadWord(fab + fabMRS)
	if err != nil {
		return 0, err
	}

	fsz, err := ctx.loadByte(fab + fabOffset("FSZ"))
	if err != nil {
		return 0, err
	}

	bls, err := ctx.loadWord(fab + fabOffset("BLS"))
	if err != nil {
		return 0, err
	}

	blockSize, ok := tapeBlockSize(bls, m.BlockSize)
	if !ok {
		return fabStatus(ctx, fab, rmsCreateFailed, ssBadAttrib)
	}

	in, err := ctx.readXABInputs(chain)
	if err != nil {
		return 0, err
	}

	attributes := ACPAttributes{RecordAttributes: tapeFAT(rfm, rat, mrs, fsz), Expires: uint64(in.Expires)}

	version := 0
	if n.HasVersion && n.Version != "" {
		if v, ok := parseOpenVersion(n.Version); ok {
			version = int(v)
		}
	}

	c := TapeCreate{
		Name:             n.File() + ";" + strconv.Itoa(version),
		Attributes:       &attributes,
		RecordAttributes: true,
		Expiration:       true,
		Today:            ctx.Session.Mounts.tapeToday(),
		Rewind:           fop&fopRWO != 0,
		CurrentPosition:  fop&fopPOS != 0,
		BlockSize:        blockSize,
		PrintControlKept: true,
	}

	// The job needs one left of its open file limit.
	if sts := ctx.fileQuota(); sts != 0 {
		return fabStatus(ctx, fab, sts, ctx.failureSTV(sts))
	}

	t, info, sts, stv := ctx.createTapeRecords(key, c)
	if sts != 0 {
		return fabStatus(ctx, fab, sts, stv)
	}

	ifi := ctx.Files.Alloc(&FileHandle{tape: t, Access: facAccess(fac, facPut)})

	// The resultant name has version 0, the version the create asked
	// for being the ACP's to give (RMS200: "MUA1:[]A.DAT;0").
	if err := ctx.reportTape(fab, nam, p, n, ifi, t, info, xabCreate, chain, version); err != nil {
		return 0, err
	}

	if err := ctx.storeWord(fab+fabIFI, ifi); err != nil {
		return 0, err
	}

	status := uint32(rmsNormal)
	if fop&fopCIF != 0 {
		status = rmsCreated
	}

	return storeStatus(ctx, fab, fabSTS, fabSTV, status)
}

// createTapeRecords makes the file c describes on the labeled tape key
// (TapeACPCreate) and gives its record stream, open to write, and its
// ID, or the RMS status and STV for why not.
func (ctx *Context) createTapeRecords(key string, c TapeCreate) (*tapeRecords, TapeFileInfo, uint32, uint32) {
	f, info, err := ctx.Session.Mounts.TapeACPCreate(key, c, true)
	if err != nil {
		sts, stv := tapeACPStatus(err)

		return nil, info, sts, stv
	}

	stream, err := f.Stream()
	if err != nil {
		_ = f.Deaccess()

		return nil, info, rmsCreateFailed, ssBadAttrib
	}

	t := &tapeRecords{
		device: key, file: f, stream: stream, attributes: f.Attributes(),
		write: true, created: true, createdAt: uint64(vmstime.FromTime(ctx.Session.Mounts.tapeNow())), owner: ctx.tapeOwner(key, f),
	}

	return t, info, 0, 0
}

// openTapeRecords opens e, a file on the labeled tape n names, and
// gives its record stream: to read from its start, or with write to
// write after its end; or the RMS status and STV for why not.
func (ctx *Context) openTapeRecords(n TapeName, e TapeEntry, write bool) (*tapeRecords, uint32, uint32, error) {
	var f *TapeFile

	err, wait := ctx.onVolume(func() (err error) {
		f, err = ctx.Session.Mounts.TapeACPAccess(n.Device, e.TapeFileInfo, TapeAccess{Write: write, Today: ctx.Session.Mounts.tapeToday()})

		return err
	})
	if wait != nil {
		return nil, 0, 0, wait
	}

	if err != nil {
		sts, stv := tapeACPStatus(err)

		return nil, sts, stv, nil
	}

	stream, err := f.Stream()
	if err != nil {
		_ = f.Deaccess()

		return nil, rmsRecordError, 0, nil
	}

	t := &tapeRecords{
		device: n.Device, file: f, stream: stream, attributes: f.Attributes(),
		write: write, owner: ctx.tapeOwner(n.Device, f),
	}

	return t, 0, 0, nil
}

// tapeOwner is the owner XABPRO gives a file on the tape key: the
// file's, else the volume's, else the process's.
func (ctx *Context) tapeOwner(key string, f *TapeFile) uint32 {
	if o := f.Attributes().Owner; o != 0 {
		return o
	}

	if m, ok := ctx.Session.lookupTape(key); ok && m.VolumeOwner != 0 {
		return m.VolumeOwner
	}

	return uint32(ctx.Identity().UIC)
}

// openTape is $OPEN of p, a file on the labeled tape key: the first of
// its name from where the tape is, round to it again (TapeFiles), RMS$_FNF
// over SS$_NOSUCHFILE if there's none.
func (ctx *Context) openTape(fab, nam uint32, p parsedName, key string, fac byte, chain []xabEntry) (uint32, error) {
	n := tapeNameOf(p, key)

	if n.Wild() {
		return fabStatus(ctx, fab, rmsWildcardError, 0)
	}

	var files []TapeEntry

	err, wait := ctx.onVolume(func() (err error) {
		files, err = ctx.Session.TapeFiles(n)

		return err
	})
	if wait != nil {
		return 0, wait
	}

	var notFound *NotFoundError
	if errors.As(err, &notFound) || err == nil && len(files) == 0 {
		return fabStatus(ctx, fab, rmsFileNotFound, ssNoSuchFile)
	}

	if err != nil {
		sts, stv := tapeACPStatus(err)

		return fabStatus(ctx, fab, sts, stv)
	}

	return ctx.openTapeFile(fab, nam, p, n, files[0], fac, chain, rmsNormal)
}

// openTapeFile opens e, the file $OPEN (or $CREATE's FOP CIF) found, for
// fac: to read from its start, or with FAC PUT to write after its end.
func (ctx *Context) openTapeFile(fab, nam uint32, p parsedName, n TapeName, e TapeEntry, fac byte, chain []xabEntry, status uint32) (uint32, error) {
	fac = facAccess(fac, facGet)

	// The job needs one left of its open file limit.
	if sts := ctx.fileQuota(); sts != 0 {
		return fabStatus(ctx, fab, sts, ctx.failureSTV(sts))
	}

	t, sts, stv, wait := ctx.openTapeRecords(n, e, fac&facPut != 0)
	if wait != nil {
		return 0, wait
	}

	if sts != 0 {
		return fabStatus(ctx, fab, sts, stv)
	}

	ifi := ctx.Files.Alloc(&FileHandle{tape: t, Access: fac})

	if err := ctx.reportTape(fab, nam, p, n, ifi, t, e.TapeFileInfo, xabOpen, chain, e.Version); err != nil {
		return 0, err
	}

	if err := ctx.storeWord(fab+fabIFI, ifi); err != nil {
		return 0, err
	}

	return storeStatus(ctx, fab, fabSTS, fabSTV, status)
}

// reportTape fills fab, nam, and chain for t, the file $CREATE or $OPEN
// (mode) has open: the NAM's resultant name "MUA1:[]NAME.TYPE;version";
// the FAB's record attributes from the labels for an open (as given
// for a create), its block size, DEV and SDC, ORG, ALQ, and DEQ 0; the
// XABs (tapeXABs).
func (ctx *Context) reportTape(fab, nam uint32, p parsedName, n TapeName, ifi uint16, t *tapeRecords, info TapeFileInfo, mode xabMode, chain []xabEntry, version int) error {
	h, _ := ctx.Files.Lookup(ifi)

	shown := p
	shown.Dir = "[]"
	shown.Ver = ";" + strconv.Itoa(version)

	found := foundFile{
		Parsed: shown, Device: n.Device,
		Name: n.Name, Type: n.Type, Version: uint16(version),
		FID:          ondisk.Fid{Num: info.ID.Num, Seq: info.ID.Seq, Rvn: byte(info.ID.Rvn)},
		ShownVersion: ";" + strconv.Itoa(version),
	}
	h.Found = &found

	if nam != 0 {
		if _, err := ctx.fillNAM(fab, nam, found, allOutputs); err != nil {
			return err
		}
	}

	if err := ctx.fillTapeFAB(fab, t, mode); err != nil {
		return err
	}

	return ctx.tapeXABs(chain, t, mode)
}

// fillTapeFAB stores t's facts in fab: for an open or a display, its
// record format, attributes (FAB$V_BLK added for a display, VMS 7.1's
// $DISPLAY of a file it was writing), largest record, and fixed control
// size from its labels; for every mode its block size, ORG, ALQ, DEQ,
// DEV, and SDC.
func (ctx *Context) fillTapeFAB(fab uint32, t *tapeRecords, mode xabMode) error {
	fat := t.attributes.RecordAttributes
	dev := ctx.tapeDevChar(t.device)

	stores := []func() error{
		func() error { return ctx.storeWord(fab+fabOffset("BLS"), t.attributes.BlockSize) },
		func() error { return ctx.storeByte(fab+fabORG, 0) },
		func() error { return ctx.storeLongword(fab+fabOffset("ALQ"), 0) },
		func() error { return ctx.storeWord(fab+fabOffset("DEQ"), 0) },
		func() error { return ctx.storeLongword(fab+fabDEV, dev) },
		func() error { return ctx.storeLongword(fab+fabSDC, dev) },
	}

	if mode != xabCreate {
		rat := fat[1]
		if mode == xabOpen {
			rat &^= fatNoSpan
		}

		stores = append(stores,
			func() error { return ctx.storeByte(fab+fabRFM, fat[0]&0x0F) },
			func() error { return ctx.storeByte(fab+fabRAT, rat) },
			func() error { return ctx.storeWord(fab+fabMRS, binary.LittleEndian.Uint16(fat[16:])) },
			func() error { return ctx.storeByte(fab+fabOffset("FSZ"), fat[15]) },
		)
	}

	for _, s := range stores {
		if err := s(); err != nil {
			return err
		}
	}

	return nil
}

// tapeXABs stores t's facts in chain's XABs, as VMS 7.1's RMS200 read
// them: XABDAT's creation date the label's (the time of the create while
// the file being created is open), revision date 0 (the create's time
// for a create), expiration date the label's, revision 0; XABFHC's end
// of file block 1 (its other fields left as they were by a create),
// its longest record the label's record size and largest its MRS;
// XABPRO's owner, protection 0, and accessibility (not for a create).
func (ctx *Context) tapeXABs(chain []xabEntry, t *tapeRecords, mode xabMode) error {
	fat := t.attributes.RecordAttributes

	created, revised := t.attributes.Created, uint64(0)
	if t.created && t.createdAt != 0 && mode == xabCreate {
		created, revised = t.createdAt, t.createdAt
	}

	for _, x := range chain {
		a := x.Addr

		var stores []func() error

		switch x.Cod {
		case xabDAT:
			stores = []func() error{
				func() error { return ctx.storeQuad(a+xabCDT, vmstime.VMSTime(created)) },
				func() error { return ctx.storeQuad(a+xabRDTq, vmstime.VMSTime(revised)) },
				func() error { return ctx.storeQuad(a+xabEDT, vmstime.VMSTime(t.attributes.Expires)) },
				func() error { return ctx.storeQuad(a+xabBDT, 0) },
				func() error { return ctx.storeWord(a+xabRVN, 0) },
			}

		case xabFHC:
			if mode == xabCreate {
				continue
			}

			stores = []func() error{
				func() error { return ctx.storeByte(a+xabRFO, fat[0]) },
				func() error { return ctx.storeByte(a+xabATR, fat[1]) },
				func() error { return ctx.storeWord(a+xabLRL, binary.LittleEndian.Uint16(fat[2:])) },
				func() error { return ctx.storeLongword(a+xabHBK, 0) },
				func() error { return ctx.storeLongword(a+xabEBK, 1) },
				func() error { return ctx.storeWord(a+xabFFB, 0) },
				func() error { return ctx.storeByte(a+xabHSZ, fat[15]) },
				func() error { return ctx.storeWord(a+xabMRZ, binary.LittleEndian.Uint16(fat[16:])) },
			}

		case xabPRO:
			if mode == xabCreate {
				continue
			}

			acc := t.attributes.Accessibility
			if acc == 0 {
				acc = mtaccDefault
			}

			stores = []func() error{
				func() error { return ctx.storeWord(a+xabPROw, 0) },
				func() error { return ctx.storeByte(a+xabMTACC, acc) },
				func() error { return ctx.storeLongword(a+xabUIC, t.owner) },
			}
		}

		for _, s := range stores {
			if err := s(); err != nil {
				return err
			}
		}
	}

	return nil
}

// displayTape is $DISPLAY of t: the FAB and XABs as $OPEN gives them,
// with FAB$V_BLK in the record attributes (VMS 7.1's R01).
func (ctx *Context) displayTape(fab uint32, h *FileHandle, chain []xabEntry) (uint32, error) {
	if err := ctx.fillTapeFAB(fab, h.tape, xabDisplay); err != nil {
		return 0, err
	}

	if err := ctx.tapeXABs(chain, h.tape, xabDisplay); err != nil {
		return 0, err
	}

	return storeStatus(ctx, fab, fabSTS, fabSTV, rmsNormal)
}

// closeTape ends t's access: a file being written gets its last block
// and its trailer labels; FOP RWC then rewinds the volume (R06). A
// volume of a set needed (a file whose volume ended at its last block)
// is waited for (onVolume): wait is the process waiting, and $CLOSE is
// called again.
func (ctx *Context) closeTape(h *FileHandle, fop uint32) (err, wait error) {
	t := h.tape

	err, wait = ctx.onVolume(func() error {
		var err error
		if t.write {
			err = t.stream.Flush()
		}

		if AsTapeVolumeNeeded(err) != nil {
			return err
		}

		if derr := t.file.Deaccess(); err == nil {
			err = derr
		}

		return err
	})
	if wait != nil {
		return nil, wait
	}

	if fop&fopRWC != 0 {
		if rerr := ctx.Session.Mounts.TapeACPRewindVolume(t.device); err == nil {
			err = rerr
		}
	}

	return err, nil
}

// rundown closes t as the image's rundown does: a file being written gets
// its last block and its trailer labels, as at $CLOSE. A volume of a set
// it would need can't be waited for there: the switch is abandoned, the
// file left unfinished (TapeAbandonSwitch).
func (t *tapeRecords) rundown() error {
	var err error
	if t.write {
		err = t.stream.Flush()
	}

	if AsTapeVolumeNeeded(err) == nil {
		if derr := t.file.Deaccess(); err == nil {
			err = derr
		}
	}

	if AsTapeVolumeNeeded(err) != nil {
		t.file.table.TapeAbandonSwitch(t.device)

		return nil
	}

	return err
}

// getTape is $GET (or, find, $FIND) of t's next record: RMS$_FAC for a
// file not open to read, RMS$_EOF at its end and after (STV 0), and for
// a file open to write, which is at its end, and for undefined records,
// which VMS 7.1's $GET gave none of (R02's UDF.DAT). A VFC record's
// fixed control goes to RAB$L_RHB, as on a disk.
func (ctx *Context) getTape(rab uint32, h *FileHandle, find bool) (uint32, error) {
	t := h.tape

	if h.Access&facGet == 0 || h.Access&facBIO != 0 && h.Access&facBRO == 0 {
		return rabStatus(ctx, rab, rmsFACNotAllowed, 0)
	}

	if !find && t.hasFound {
		record := t.found
		t.found, t.hasFound = nil, false

		return ctx.storeTapeRecord(rab, t, record)
	}

	record, sts, wait := t.next(ctx)
	if wait != nil {
		return 0, wait
	}

	if sts != 0 {
		return rabStatus(ctx, rab, sts, 0)
	}

	if find {
		t.found, t.hasFound = bytes.Clone(record), true

		return rabStatus(ctx, rab, rmsNormal, 0)
	}

	return ctx.storeTapeRecord(rab, t, record)
}

// next is t's next record, whole, or the RMS status for why there is
// none: RMS$_EOF at the end and after, and for a file open to write,
// which is at its end, and for undefined records (getTape). A volume of
// a set needed is waited for through ctx (onVolume): wait is the
// process waiting.
func (t *tapeRecords) next(ctx *Context) (record []byte, sts uint32, wait error) {
	if t.write || t.eof || t.stream.Format() == ondisk.RecordFormatUndefined {
		return nil, rmsEOF, nil
	}

	err, wait := ctx.onVolume(func() (err error) {
		record, err = t.stream.Get()

		return err
	})
	if wait != nil {
		return nil, 0, wait
	}

	switch {
	case errors.Is(err, ErrACPEndOfFile):
		t.eof = true

		return nil, rmsEOF, nil
	case errors.Is(err, ErrTapeBadRecord):
		return nil, rmsRecordError, nil
	case err != nil:
		return nil, tapeErrorStatus(err), nil
	}

	return record, 0, nil
}

// put writes record, its fixed control already before it, at t's end:
// RMS$_FAC for a file not open to write (access is the open's), RMS$_RSZ
// for a record the file's blocks or its fixed size don't take (R02).
func (t *tapeRecords) put(ctx *Context, access byte, record []byte) (uint32, error) {
	if !t.write || access&facPut == 0 {
		return rmsFACNotAllowed, nil
	}

	err, wait := ctx.onVolume(func() error { return t.stream.Put(record) })
	if wait != nil {
		return 0, wait
	}

	if err != nil {
		if errors.Is(err, ErrTapeRecordSize) {
			return rmsRecordSize, nil
		}

		return tapeErrorStatus(err), nil
	}

	return rmsNormal, nil
}

// storeTapeRecord gives a $GET record: a VFC record's fixed control to
// RAB$L_RHB, as on a disk, the rest to the user's buffer.
func (ctx *Context) storeTapeRecord(rab uint32, t *tapeRecords, record []byte) (uint32, error) {
	if size := t.vfcSize(); size > 0 {
		var err error
		if record, err = ctx.storeRHB(rab, size, record); err != nil {
			return 0, err
		}
	}

	return storeRecord(ctx, rab, record)
}

// vfcSize is the fixed control's size of a VFC file, 0 for any other.
func (t *tapeRecords) vfcSize() int {
	if t.stream.Format() != ondisk.RecordFormatVFC {
		return 0
	}

	return int(t.attributes.RecordAttributes[15])
}

// putTape is $PUT of record, its fixed control already before it: RMS$_FAC
// for a file not open to write, RMS$_RSZ for a record the file's blocks
// or its fixed size don't take (R02).
func (ctx *Context) putTape(rab uint32, h *FileHandle, record []byte) (uint32, error) {
	sts, wait := h.tape.put(ctx, h.Access, record)
	if wait != nil {
		return 0, wait
	}

	return rabStatus(ctx, rab, sts, 0)
}

// rewindTape is $REWIND: the file read again from its first record.
func (ctx *Context) rewindTape(rab uint32, h *FileHandle) (uint32, error) {
	t := h.tape

	if t.write {
		err, wait := ctx.onVolume(t.stream.Flush)
		if wait != nil {
			return 0, wait
		}

		if err != nil {
			return rabStatus(ctx, rab, tapeErrorStatus(err), 0)
		}
	}

	if err := ctx.Session.Mounts.TapeACPRewindFile(t.device, t.file); err != nil {
		return rabStatus(ctx, rab, tapeErrorStatus(err), 0)
	}

	t.stream.Reset()
	t.eof, t.found, t.hasFound = false, nil, false

	return rabStatus(ctx, rab, rmsNormal, 0)
}

// readTape is $READ of t's next block: the block in the user buffer,
// RAB$W_RSZ its length, RAB$L_BKT 0; RMS$_EOF past the last, RSZ 0; a
// buffer shorter than the block RMS$_RER over SS$_DATAOVERUN, RSZ 0, the
// block passed (R05).
func (ctx *Context) readTape(rab uint32, h *FileHandle) (uint32, error) {
	t := h.tape

	if h.Access&(facBIO|facBRO) == 0 || t.write {
		return rabStatus(ctx, rab, rmsFACNotAllowed, 0)
	}

	usz, err := ctx.loadWord(rab + rabUSZ)
	if err != nil {
		return 0, err
	}

	if err := ctx.storeLongword(rab+rabBKT, 0); err != nil {
		return 0, err
	}

	if err := ctx.storeWord(rab+rabRSZ, 0); err != nil {
		return 0, err
	}

	if t.eof {
		return rabStatus(ctx, rab, rmsEOF, 0)
	}

	var r TapeResult

	err, wait := ctx.onVolume(func() (err error) {
		r, err = t.file.Read(tapeReadSize)

		return err
	})
	if wait != nil {
		return 0, wait
	}

	if errors.Is(err, ErrACPEndOfFile) || err == nil && r.Outcome == TapeMark {
		t.eof = true

		return rabStatus(ctx, rab, rmsEOF, 0)
	}

	if err != nil {
		return rabStatus(ctx, rab, tapeErrorStatus(err), 0)
	}

	if len(r.Data) > int(usz) {
		return rabStatus(ctx, rab, rmsRecordError, ssDataOverrun)
	}

	ubf, err := ctx.loadLongword(rab + rabUBF)
	if err != nil {
		return 0, err
	}

	if err := ctx.storeBytes(ubf, r.Data); err != nil {
		return 0, err
	}

	if err := ctx.storeWord(rab+rabRSZ, uint16(len(r.Data))); err != nil {
		return 0, err
	}

	return rabStatus(ctx, rab, rmsNormal, 0)
}

// writeTape is $WRITE of RAB$W_RSZ bytes as the file's next block:
// RMS$_FAC for a file not open to write (R05).
func (ctx *Context) writeTape(rab uint32, h *FileHandle) (uint32, error) {
	t := h.tape

	if !t.write || h.Access&facPut == 0 {
		return rabStatus(ctx, rab, rmsFACNotAllowed, 0)
	}

	rsz, err := ctx.loadWord(rab + rabRSZ)
	if err != nil {
		return 0, err
	}

	rbf, err := ctx.loadLongword(rab + rabRBF)
	if err != nil {
		return 0, err
	}

	data, err := ctx.loadBytes(rbf, int(rsz))
	if err != nil {
		return 0, err
	}

	var r TapeResult

	err, wait := ctx.onVolume(func() (err error) {
		r, err = t.file.Write(data)

		return err
	})
	if wait != nil {
		return 0, wait
	}

	if err == nil && r.Outcome != TapeOK {
		err = tapeFailure(r, nil)
	}

	if err != nil {
		return rabStatus(ctx, rab, tapeErrorStatus(err), 0)
	}

	return rabStatus(ctx, rab, rmsNormal, 0)
}

// tapeRABService is a RAB service on a tape file.
type tapeRABService func(ctx *Context, rab uint32, h *FileHandle) (uint32, error)

// tapeStatus is a service that only gives sts, STV 0.
func tapeStatus(sts uint32) tapeRABService {
	return func(ctx *Context, rab uint32, _ *FileHandle) (uint32, error) {
		return rabStatus(ctx, rab, sts, 0)
	}
}

// tapeRABServices are the RAB services past $GET and $PUT on a tape
// file, by the service's name: VMS 7.1's statuses for what a tape can't
// do (R04: $UPDATE and $TRUNCATE RMS$_CUR, $DELETE RMS$_IOP, $FLUSH
// success), and the rest carried out.
var tapeRABServices = map[string]tapeRABService{
	"FIND": func(ctx *Context, rab uint32, h *FileHandle) (uint32, error) {
		return ctx.getTape(rab, h, true)
	},
	"REWIND":     func(ctx *Context, rab uint32, h *FileHandle) (uint32, error) { return ctx.rewindTape(rab, h) },
	"READ":       func(ctx *Context, rab uint32, h *FileHandle) (uint32, error) { return ctx.readTape(rab, h) },
	"WRITE":      func(ctx *Context, rab uint32, h *FileHandle) (uint32, error) { return ctx.writeTape(rab, h) },
	"SPACE":      func(ctx *Context, rab uint32, h *FileHandle) (uint32, error) { return ctx.spaceTape(rab, h) },
	"UPDATE":     tapeStatus(rmsNoCurrent),
	"TRUNCATE":   tapeStatus(rmsNoCurrent),
	"DELETE":     tapeStatus(rmsIOP),
	"FLUSH":      tapeStatus(rmsNormal),
	"FREE":       tapeStatus(rmsNormal),
	"RELEASE":    tapeStatus(rmsNormal),
	"DISCONNECT": tapeStatus(rmsNormal),
	"NXTVOL":     func(ctx *Context, rab uint32, h *FileHandle) (uint32, error) { return ctx.nextVolumeTape(rab, h) },
}

// nextVolumeTape is $NXTVOL on a tape file (TapeFile.NextVolume): the
// set's next volume, the next $GET reading its first record (VMS 7.1's
// record 487 of BIG.DAT, testdata/rms200b's N01), or a file written
// going on there, its records so far written first; RMS$_EOF for a file
// whose last section is on this volume (R04), the file then at its end.
func (ctx *Context) nextVolumeTape(rab uint32, h *FileHandle) (uint32, error) {
	t := h.tape

	err, wait := ctx.onVolume(func() error {
		if t.write {
			if err := t.stream.Flush(); err != nil {
				return err
			}
		}

		return t.file.NextVolume()
	})
	if wait != nil {
		return 0, wait
	}

	switch {
	case errors.Is(err, ErrACPEndOfFile):
		t.eof = true

		return rabStatus(ctx, rab, rmsEOF, 0)
	case err != nil:
		return rabStatus(ctx, rab, tapeErrorStatus(err), 0)
	}

	t.stream.Reset()
	t.eof, t.found, t.hasFound = false, nil, false

	return rabStatus(ctx, rab, rmsNormal, 0)
}

// tapeRAB carries out service on h, a tape file: a table lookup.
func (ctx *Context) tapeRAB(service string, rab uint32, h *FileHandle) (uint32, error) {
	if service == "DISCONNECT" {
		if err := ctx.storeWord(rab+rabISI, 0); err != nil {
			return 0, err
		}
	}

	return tapeRABServices[service](ctx, rab, h)
}

// spaceTape is $SPACE: a record stream's RMS$_IOP, RAB$L_BKT left as it
// was (R01); a block stream's place moved RAB$L_BKT blocks, back if
// negative, RAB$L_STV the blocks moved (the RMS manual's $SPACE,
// unconfirmed on VMS).
func (ctx *Context) spaceTape(rab uint32, h *FileHandle) (uint32, error) {
	if h.Access&(facBIO|facBRO) == 0 {
		return rabStatus(ctx, rab, rmsIOP, 0)
	}

	bkt, err := ctx.loadLongword(rab + rabBKT)
	if err != nil {
		return 0, err
	}

	moved, err := ctx.Session.Mounts.TapeACPSpace(h.tape.device, h.tape.file, int(int32(bkt)))
	if err != nil && !errors.Is(err, ErrACPEndOfFile) && !errors.Is(err, ErrTapeBeginningOfFile) {
		return rabStatus(ctx, rab, tapeErrorStatus(err), 0)
	}

	h.tape.eof = false

	return rabStatus(ctx, rab, rmsNormal, uint32(max(moved, -moved)))
}

// SysNxtvol implements SYS$NXTVOL (RAB at argv[0]): on a tape file, the
// next volume of a volume set, which a single volume hasn't, RMS$_EOF
// as VMS 7.1's on a file at its end (R04); on any other file RMS$_IOP
// (unconfirmed).
func SysNxtvol(ctx *Context, argv []uint32) (uint32, error) {
	rabAddr := argv[0]

	h, sts, err := ctx.streamOf(rabAddr)
	if err != nil || sts != 0 {
		return sts, err
	}

	if h.IsTape() {
		return ctx.tapeRAB("NXTVOL", rabAddr, h)
	}

	return rabStatus(ctx, rabAddr, rmsIOP, 0)
}

// A plain $SEARCH of a tape keeps its place in NAM$L_WCC: the file the
// search started from (the tape's place at its first call) shifted by
// wccTapeShift, and how many files it has returned in the bits below.
// The high word is never wccContext's 1, and the file count stays
// below wccDone's bit.
const (
	wccTapeShift = 17
	wccTapeCount = 1<<wccTapeShift - 1

	// wccIndexBits are the bits of the file the search started from
	// that hold its index on its volume; its relative volume, less one,
	// is above them, 0 for a single volume.
	wccIndexBits = 10
)

// wcc is p as a search's NAM$L_WCC keeps it, before the shift.
func (p tapePlace) wcc() uint32 {
	return uint32(max(p.relative, 1)-1)<<wccIndexBits | uint32(p.index)
}

// wccPlace is the place wcc (shifted down) keeps.
func wccPlace(wcc uint32) tapePlace {
	return tapePlace{relative: int(wcc>>wccIndexBits) + 1, index: int(wcc & (1<<wccIndexBits - 1))}
}

// searchTape is $SEARCH of p, a name on the labeled tape key: each file
// p names in turn, in the order the tape gives them (TapeFiles), its
// resultant string "MUA1:[]NAME.TYPE;1" whatever the directory p gave,
// then RMS$_NMF over SS$_NOMOREFILES, or RMS$_FNF over SS$_NOSUCHFILE
// when nothing matched (VMS 7.1: testdata/rms200's R03). The search
// goes on from the file it started at even when the tape has moved
// since (a file of it opened between calls). The version is matched as
// a lookup's (TapeName's matchesVersion: none and 0 match any).
func (ctx *Context) searchTape(nam, wcc uint32, p parsedName, key string) (sts, stv uint32, err error) {
	n := tapeNameOf(p, key)

	// The string a search that ends leaves names the tape's directory,
	// "[]" (VMS 7.1's TYPE MUA0:NOSUCH.TXT: SEARCHFAIL of
	// "MUA0:[]NOSUCH.TXT;", testdata/rms200's C04).
	p.Dir = "[]"

	if wcc == wccDone {
		return rmsNoMoreFiles, ssNoMoreFiles, nil
	}

	start, count := wccPlace(wcc>>wccTapeShift), int(wcc&wccTapeCount)
	if wcc == 0 {
		start, count = ctx.Session.Mounts.tapeNext(key), 0
	}

	var files []TapeEntry

	// A name without a wildcard stops at its first match, as a lookup
	// does: VMS 7.1's TYPE MUA1:SMALL.DAT, after BIG.DAT was read across
	// a set to its second volume, asked for no volume (testdata/rms200b's
	// C01).
	err, wait := ctx.onVolume(func() (err error) {
		files, err = ctx.Session.tapeFilesFrom(n, start, n.Search(), wcc == 0)

		return err
	})
	if wait != nil {
		return 0, 0, wait
	}
	if err != nil {
		sts, stv := tapeACPStatus(err)

		return sts, stv, ctx.endSearch(nam, p)
	}

	if count >= len(files) {
		if err := ctx.endSearch(nam, p); err != nil {
			return 0, 0, err
		}

		if count == 0 {
			return rmsFileNotFound, ssNoSuchFile, nil
		}

		return rmsNoMoreFiles, ssNoMoreFiles, nil
	}

	e := files[count]
	name, typ, _ := strings.Cut(e.Name, ".")

	f := fileName{Dev: p.Dev, Dir: "[]", Name: name, Type: "." + typ, Ver: ";" + strconv.Itoa(e.Version)}

	rss, err := ctx.loadByte(nam + namRSS)
	if err != nil {
		return 0, 0, err
	}

	rsa, err := ctx.loadLongword(nam + namRSA)
	if err != nil {
		return 0, 0, err
	}

	overflow, err := ctx.storeNameString(nam, rsa, rss, namRSL, f)
	if err != nil {
		return 0, 0, err
	}

	if err := ctx.storeLongword(nam+namWCC, start.wcc()<<wccTapeShift|uint32(count+1)); err != nil {
		return 0, 0, err
	}

	if overflow {
		return rmsRSSError, 0, nil
	}

	return rmsNormal, 0, nil
}
