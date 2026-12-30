package rms

import (
	"errors"

	"github.com/tucats/ods2/ondisk"
	"github.com/tucats/ods2/volume"
)

// The terminal. A file specification whose device is the process's own
// terminal opens no file: SYS$CREATE and SYS$OPEN bind an IFI to the
// process's console stream (Context.Console and ConsoleIn), as real,
// unmodified VAX/VMS software opens "TT:" or "TTA0:" (ordinary VMS
// behavior, not a govax shortcut; docs/planning/PHASE-22 - ODS2.md's "Why this
// phase looks different"). Which device that is, and whether a device is
// a terminal at all, are the system's to say (TerminalFinder): this
// package has no device classes of its own (mount.go's MountTable avoids
// them too).

// defaultTerminalDevice is the process's terminal when nothing says
// otherwise (no TerminalFinder): the console's, "TTA0".
const defaultTerminalDevice = "TTA0"

// TerminalFinder is what a DeviceOpener may also answer: whether device
// (a physical name, without its underscore and colon) is a terminal, and
// whether it is the process's own terminal.
type TerminalFinder interface {
	TerminalDevice(device string) (terminal, own bool)
}

// terminalDevice reports whether device (a device name as a parsed
// specification gives it) is a terminal, and whether it is the process's
// own: Devices' answer, or, with no TerminalFinder to ask, whether it is
// TTA0, the console.
func (ctx *Context) terminalDevice(device string) (terminal, own bool) {
	device = normalizeDeviceName(device)
	if device == "" {
		return false, false
	}

	if finder, ok := ctx.Devices.(TerminalFinder); ok {
		return finder.TerminalDevice(device)
	}

	if s := ctx.Session; s != nil && s.Terminals != nil {
		return s.Terminals.TerminalDevice(device)
	}

	own = device == defaultTerminalDevice

	return own, own
}

// isOwnTerminal reports whether device is the process's own terminal.
func (ctx *Context) isOwnTerminal(device string) bool {
	_, own := ctx.terminalDevice(device)

	return own
}

// SysCreate implements SYS$CREATE: given a FAB's VAX address (argv[0]),
// creates a new file (or, for the process's terminal, simply binds an IFI
// to the console) for output access, and stores the resulting IFI back
// into the FAB's FAB$W_IFI field.
//
// Sequential, relative (relative.go), and indexed (indexed.go) files are
// made; anything else in FAB$B_ORG is RMS$_ORG.
func SysCreate(ctx *Context, argv []uint32) (uint32, error) {
	fabAddr := argv[0]

	fac, err := ctx.loadByte(fabAddr + fabFAC)
	if err != nil {
		return 0, err
	}

	// $CREATE implies PUT, whatever the FAB asks for: one that asks for
	// no access is created for PUT, and one that asks for GET alone is
	// created too, and its records can be put. VMS 7.1 did both, and
	// left the FAB's FAC as it was (testdata/svc211's F2 and F3). Block
	// access alone stays as it is asked (facAccess).
	fac = facAccess(fac, facPut)
	if fac&(facBIO|facBRO) == 0 {
		fac |= facPut
	}

	nam, failStatus, err := fabNAMBlock(ctx, fabAddr)
	if err != nil {
		return 0, err
	}

	if failStatus != 0 {
		return fabStatus(ctx, fabAddr, failStatus, 0)
	}

	// The XAB chain is checked once the name is processed: VMS writes
	// the expanded string first (the oracle's XAB cases 5, 6, and 8).
	chain, xabSts, xabSTV, err := ctx.xabChain(fabAddr)
	if err != nil {
		return 0, err
	}

	fop, err := ctx.loadLongword(fabAddr + fabFOP)
	if err != nil {
		return 0, err
	}

	// FAB$V_PPF is for opens in executive mode, which no program's is:
	// VMS 7.1 refused it before processing the name (testdata/ppf71's
	// O5).
	if fop&fopPPF != 0 {
		return fabStatus(ctx, fabAddr, rmsPrivilegeViolation, 0)
	}

	// FAB$L_ALQ as the program set it: a user file open's end of file
	// (ufoEndOfFile), before the create writes back the allocation.
	alqInput, err := ctx.loadLongword(fabAddr + fabOffset("ALQ"))
	if err != nil {
		return 0, err
	}

	if shr, err := ctx.loadByte(fabAddr + fabSHR); err != nil {
		return 0, err
	} else if sts := ufoSharing(fop, fac, shr); sts != 0 {
		return fabStatus(ctx, fabAddr, sts, 0)
	} else if sts := blockSharing(fac, shr); sts != 0 {
		return fabStatus(ctx, fabAddr, sts, 0)
	}

	// The spec's logical names are translated ("SYS$OUTPUT" becomes the
	// console terminal) and the default device and directory applied.
	// A search list creates the file in its first element, as RMS does.
	// The NAM's outputs start clear; the expanded string and FNB are
	// written even when the create then fails (the oracle's CREATE cases
	// 3, 8, and 9).
	if nam != 0 {
		if err := ctx.clearNAMOpenOutputs(nam); err != nil {
			return 0, err
		}
	}

	names, failStatus, err := ctx.expandFAB(fabAddr, nam)
	if err != nil {
		return 0, err
	}

	if failStatus != 0 {
		return fabStatus(ctx, fabAddr, failStatus, 0)
	}

	p := names[0]

	if nam != 0 {
		if failStatus, err = ctx.expandedOrESS(nam, p); err != nil || failStatus != 0 {
			if err != nil {
				return 0, err
			}

			return fabStatus(ctx, fabAddr, failStatus, 0)
		}
	}

	if xabSts != 0 {
		return fabStatus(ctx, fabAddr, xabSts, xabSTV)
	}

	if p.FNB&fnbWildcard != 0 {
		return fabStatus(ctx, fabAddr, rmsWildcardError, 0)
	}

	// A process-permanent file is reached indirectly, $CREATE being
	// $OPEN then (ppfaccess.go).
	if p.Permanent != nil {
		return ctx.openIndirect(fabAddr, nam, p, fop, false)
	}

	// A file on a labeled tape (rmstape.go).
	if key, ok := ctx.tapeDevice(p); ok {
		return ctx.createTape(fabAddr, nam, p, key, fac, fop, chain)
	}

	var (
		ifi        uint16
		created    bool
		superseded bool
		device     string
	)

	devIFI, isDevice, devStatus, devSTV, err := ctx.openRecordDevice(fabAddr, p.Lookup, p.Name+p.Type, fac)
	if err != nil {
		return 0, err
	}

	switch {
	case isDevice && devStatus != 0:
		return fabStatus(ctx, fabAddr, devStatus, devSTV)
	case isDevice:
		ifi, device = devIFI, p.Lookup
	case ctx.isOwnTerminal(p.Lookup):
		ifi, device = ctx.Files.Alloc(&FileHandle{Console: ctx.Console, Access: fac}), p.Lookup
	default:
		// A XABPRO's owner and protection are the new file's
		// (profile.go), chosen before it's made: an owner the process
		// may not give makes nothing.
		in, err := ctx.readXABInputs(chain)
		if err != nil {
			return 0, err
		}

		var explicit ExplicitProfile
		if in.HasPro {
			explicit = ExplicitProfile{Owner: uicOf(in.Owner), Protection: WholeProtection(in.Protection)}
		}

		newIFI, found, opened, plan, failStatus, failSTV, err := createOnVolume(ctx, fabAddr, fac, p, fop&fopCIF != 0, ctx.creator(explicit))
		if err != nil {
			return 0, err
		}

		if failStatus != 0 {
			if failSTV == 0 {
				failSTV = ctx.failureSTV(failStatus)
			}

			return fabStatus(ctx, fabAddr, failStatus, failSTV)
		}

		if !opened {
			ctx.countIO(ioCreateBuffered, ioCreateDirect)
		}

		// A new file takes the XABs' attributes; then, new or opened by
		// CIF, its NAM, FAB, and XABs report it.
		if !opened {
			h, _ := ctx.Files.Lookup(newIFI)

			alq, err := ctx.loadLongword(fabAddr + fabOffset("ALQ"))
			if err != nil {
				return 0, err
			}

			if in.HasAll {
				alq = in.Alloc
			}

			// An indexed file's allocation is its areas', which its
			// prolog's writing asks for (indexed.go), and its default
			// extension area 0's.
			if plan != nil {
				alq, in.HasAll = 0, false
			}

			// A relative file has its prologue at least (relative.go).
			relative := isRelative(h.File)
			if relative {
				alq = max(alq, 1)
			}

			if err := applyCreateXABs(h.File, in, alq); err != nil {
				ctx.abandon(newIFI)

				return fabStatus(ctx, fabAddr, rmsDeviceError, 0)
			}

			// A sequential or relative file's FOP CTG or CBT marks its
			// header when it was given blocks in one run, as VMS 7.1's
			// CREATE/FDL files were (testdata/idx88's round 3: C29 and
			// C2A; C2G's CONTIGUOUS with no allocation has neither). An
			// indexed file's comes from its areas (indexed.go).
			if plan == nil && alq > 0 {
				if err := markContiguity(h.File, fop); err != nil {
					ctx.abandon(newIFI)

					return fabStatus(ctx, fabAddr, rmsDeviceError, 0)
				}
			}

			if plan != nil {
				sts, stv, err := ctx.initIndexed(h.File, plan)
				if err != nil {
					return 0, err
				}

				if sts != 0 {
					ctx.abandon(newIFI)

					return fabStatus(ctx, fabAddr, sts, stv)
				}
			}

			if relative {
				mrn, err := ctx.loadLongword(fabAddr + fabMRN)
				if err != nil {
					return 0, err
				}

				if err := initRelative(h.File, mrn); err != nil {
					ctx.abandon(newIFI)

					return fabStatus(ctx, fabAddr, rmsDeviceError, 0)
				}
			}
		}

		mode := xabCreate
		if opened {
			mode = xabOpen
		}

		sts, err := ctx.reportOpened(fabAddr, nam, newIFI, found, chain, allOutputs, mode)
		if err != nil {
			return 0, err
		}

		if sts != 0 {
			return fabStatus(ctx, fabAddr, sts, 0)
		}

		ifi = newIFI
		created = !opened
		superseded = found.Superseded
		device = found.Device
	}

	if err := ctx.storeWord(fabAddr+fabIFI, ifi); err != nil {
		return 0, err
	}

	// RMS$_CREATED says FAB$V_CIF made a new file; an ordinary create
	// is RMS$_NORMAL (the oracle's CREATE case 1).
	status := uint32(rmsNormal)

	switch {
	case superseded:
		status = rmsSupersede
	case created && fop&fopCIF != 0:
		status = rmsCreated
	}

	// FAB$V_UFO: the file goes to a channel instead (ufo.go), a new
	// one ending where FAB$L_ALQ does.
	if fop&fopUFO != 0 {
		if created {
			ctx.ufoEndOfFile(ifi, alqInput)
		}

		return ctx.userFileOpen(fabAddr, ifi, device, status)
	}

	return storeStatus(ctx, fabAddr, fabSTS, fabSTV, status)
}

// createOnVolume is SysCreate's real-ODS-2-volume path: everything after
// "this isn't the process's terminal" — resolving spec.Device to
// a mounted volume, validating the FAB's own record-organization/-format
// fields, creating the file via ods2's volume.CreateFile, and allocating
// an IFI for the result. who is the creating process, with the XABPRO's
// owner and protection (profile.go).
//
// Its three-result shape keeps SysCreate itself simple: err is a genuine
// Go/VAX-memory-access failure (propagate it up unchanged, exactly like
// every direct ctx.load*/ctx.store* call already does); a nonzero
// failStatus is an ordinary RMS$_ failure this function detected on its
// own (the caller stores it into the FAB and returns it as R0, via
// storeStatus); and, when both are zero-valued, ifi is the freshly
// allocated handle for the newly created file.
//
// An indexed file's $CREATE is checked here, before the file exists
// (indexed.go): plan is what initIndexed makes of it, and failSTV a
// refusal's STV, 0 for stvFor's.
func createOnVolume(ctx *Context, fabAddr uint32, fac byte, p parsedName, cif bool, who creator) (ifi uint16, found foundFile, opened bool, plan *indexedPlan, failStatus, failSTV uint32, err error) {
	spec := p.spec()

	// A device with no volume: RMS$_DEV for a name the system has no
	// device of, RMS$_DNR otherwise, as $OPEN says (unmountedStatus;
	// testdata/msg157's O04).
	vol, ok := ctx.lookupVolumeToOpen(spec.Device)
	if !ok {
		return 0, found, false, nil, ctx.unmountedStatus(spec.Device), 0, nil
	}

	// The device's block size is the FAB's once the device is found,
	// whether the create then succeeds or not (the oracle's CREATE cases
	// 3 and 8).
	if err := ctx.storeWord(fabAddr+fabOffset("BLS"), ondisk.BlockSize); err != nil {
		return 0, found, false, nil, 0, 0, err
	}

	if !ctx.Mounts.Writable(spec.Device) {
		return 0, found, false, nil, rmsPrivilegeViolation, 0, nil
	}

	org, err := ctx.loadByte(fabAddr + fabORG)
	if err != nil {
		return 0, found, false, nil, 0, 0, err
	}

	// Sequential, relative (relative.go), and indexed files (indexed.go).
	if org != orgSeq && org != orgRel && org != orgIdx {
		return 0, found, false, nil, rmsInvalidOrg, 0, nil
	}

	rfm, err := ctx.loadByte(fabAddr + fabRFM)
	if err != nil {
		return 0, found, false, nil, 0, 0, err
	}

	// FAB$C_UDF (0), undefined records, is a sequential file's only: VMS
	// 7.1's CREATE/FDL made one from FORMAT undefined (testdata/idx88's
	// round 3, C28). A relative or indexed file of them is RMS$_RFM
	// (unconfirmed: govax's choice).
	format := ondisk.RecordFormat(rfm)
	if format > ondisk.RecordFormatStreamCR || (format == ondisk.RecordFormatUndefined && org != orgSeq) {
		return 0, found, false, nil, rmsInvalidRFM, 0, nil
	}

	rat, err := ctx.loadByte(fabAddr + fabRAT)
	if err != nil {
		return 0, found, false, nil, 0, 0, err
	}

	// A stream file with no carriage control is given carriage return
	// carriage control, in the FAB and so in the new file's header
	// (streamAttributes; VMS 7.1 had set FAB$B_RAT so when it refused a
	// relative stream file, FOR81R's #19).
	if with := streamAttributes(format, rat); with != rat {
		rat = with

		if err := ctx.storeByte(fabAddr+fabRAT, rat); err != nil {
			return 0, found, false, nil, 0, 0, err
		}
	}

	mrs, err := ctx.loadWord(fabAddr + fabMRS)
	if err != nil {
		return 0, found, false, nil, 0, 0, err
	}

	// A fixed-length record needs a length, and one that fits a word's
	// positive values (VMS 7.1: testdata/for81, FOR81R and FOR81's #205).
	if format == ondisk.RecordFormatFixed && (mrs == 0 || mrs > maxFixedRecord) {
		return 0, found, false, nil, rmsInvalidMRS, 0, nil
	}

	// A VFC record's fixed control is FAB$B_FSZ bytes, 0 meaning 2 (RMS
	// manual, FAB$B_FSZ).
	var fsz byte

	if format == ondisk.RecordFormatVFC {
		if fsz, err = ctx.loadByte(fabAddr + fabOffset("FSZ")); err != nil {
			return 0, found, false, nil, 0, 0, err
		}

		if fsz == 0 {
			fsz = 2
		}
	}

	var bks byte

	if org == orgRel {
		var sts uint32
		if bks, sts, err = ctx.checkRelativeCreate(fabAddr, format, mrs, fsz); err != nil || sts != 0 {
			return 0, found, false, nil, sts, 0, err
		}
	}

	if org == orgIdx {
		var sts, stv uint32
		if plan, sts, stv, err = ctx.checkIndexedCreate(fabAddr, format, mrs); err != nil || sts != 0 {
			return 0, found, false, nil, sts, stv, err
		}

		bks = plan.bks
	}

	shr, err := ctx.loadByte(fabAddr + fabSHR)
	if err != nil {
		return 0, found, false, nil, 0, 0, err
	}

	// A name with neither a name nor a type is made as ".;1": VMS 7.1's
	// CREATE/FDL with no file named and no FILE NAME made DUA1:[R3].;1
	// (testdata/idx88's round 3, C2.C).
	creds := who.creds

	dir, err := resolveChecked(creds, vol, spec.Dirs)
	if err != nil {
		return 0, found, false, nil, ctx.directoryStatus(err), 0, nil
	}

	name := specFileName(spec)

	version, ok := parseOpenVersion(spec.Version)
	if !ok {
		return 0, found, false, nil, rmsInvalidVersion, 0, nil
	}

	// FAB$V_CIF: a file that's already there is opened instead, which
	// needs only a lookup in the directory.
	if cif && needLookup.allows(creds, vol, dir) {
		if entry, sts := lookupVersion(dir, name, spec.Version); sts == 0 {
			ifi, sts, err := openFID(ctx, fac, shr, spec.Device, vol, entry.Fid)
			if err != nil || sts != 0 {
				return 0, found, false, nil, sts, 0, err
			}

			n, t := splitEntryName(entry.Name)
			found = foundFile{
				Parsed: p, Device: spec.Device, Dirs: spec.Dirs,
				Name: n, Type: t, Version: entry.Version,
				FID: entry.Fid, DID: dir.Header.Fid,
			}

			return ifi, found, true, nil, 0, 0, nil
		}
	}

	// FAB$V_MXV: the version is the higher of the one given and one more
	// than the directory's highest (the RMS manual's FAB$L_FOP), so FDL's
	// MAXIMIZE_VERSION, a default, made [IN]S35.IDX;2 from a NAME of
	// S35.IDX;1 (testdata/idx88's round 3, C13).
	fopIn, err := ctx.loadLongword(fabAddr + fabFOP)
	if err != nil {
		return 0, found, false, nil, 0, 0, err
	}

	// Anything else makes an entry in the directory, and a new version
	// asks more of the versions already there (newVersionAllowed); FOP
	// SUP replaces the version named, if it's there (supersede).
	if !needCreate.allows(creds, vol, dir) {
		return 0, found, false, nil, ctx.denied(), 0, nil
	}

	replaced, sts := ctx.supersedeTarget(creds, vol, dir, name, version, fopIn)
	if sts != 0 {
		return 0, found, false, nil, sts, 0, nil
	}

	if replaced == nil && !newVersionAllowed(creds, vol, dir, name) {
		return 0, found, false, nil, ctx.denied(), 0, nil
	}

	// The job needs one left of its open file limit, before anything is
	// made or replaced.
	if sts := ctx.fileQuota(); sts != 0 {
		return 0, found, false, nil, sts, 0, nil
	}

	if version == 0 || fopIn&fopMXV != 0 {
		next, err := dir.NextVersion(name)
		if err != nil {
			return 0, found, false, nil, rmsDeviceError, 0, nil
		}

		version = max(version, next)
	}

	bm, err := dir.Device.Bitmap()
	if err != nil {
		return 0, found, false, nil, 0, 0, err
	}

	ib, err := dir.Device.IndexBitmap()
	if err != nil {
		return 0, found, false, nil, 0, 0, err
	}

	// FAB$W_DEQ is the file's default extension quantity, kept in its
	// header (the RMS manual, FAB$W_DEQ); an XABALL's DEQ, applied later
	// with the XABs, takes its place.
	deq, err := ctx.loadWord(fabAddr + fabOffset("DEQ"))
	if err != nil {
		return 0, found, false, nil, 0, 0, err
	}

	// The header's record type byte holds the organization in its high
	// nibble, the record format in its low one.
	recAttr := ondisk.RecAttr{
		Format:        ondisk.RecordFormat(org | rfm),
		Attributes:    rat,
		MaxRecordSize: mrs,
		DefaultExtend: deq,
		VfcSize:       fsz,
		BucketSize:    bks,
	}

	// A fixed-length file's longest record is its one size (XAB$W_LRL), and
	// so is a relative file's, whatever its format (VMS 7.1: FOR81R).
	if format == ondisk.RecordFormatFixed || org == orgRel {
		recAttr.RecordSize = mrs
	}

	profile, err := newFileProfile(who, vol, dir, name)
	if err != nil {
		return 0, found, false, nil, rmsPrivilegeViolation, ssNoPriv, nil
	}

	// The file superseded goes once the new one's profile, which may come
	// from it, has been chosen.
	if replaced != nil {
		if err := volume.DeleteFile(dir, replaced.Name, replaced.Version, bm, ib); err != nil {
			return 0, found, false, nil, rmsDeviceError, 0, nil
		}
	}

	f, err := vol.CreateFileVersionWith(dir, name, version, recAttr, profile, bm, ib)
	if errors.Is(err, volume.ErrExists) {
		return 0, found, false, nil, rmsFileExists, 0, nil
	}

	// A volume with no room for the file's header or blocks is RMS$_FUL
	// (unconfirmed: docs/planning/PHASE-113 - Fortran errata.md, subtask 12).
	if DeviceFull(err) {
		return 0, found, false, nil, rmsDeviceFull, ssDeviceFull, nil
	}

	// A header the volume couldn't make is RMS$_CRE with the reason its
	// STV, SS$_HEADERFULL as VMS 7.1 said it (testdata/err113, round 2's
	// HDRFULL).
	if stv, ok := createFailure(err); ok {
		return 0, found, false, nil, rmsCreateFailed, stv, nil
	}

	if err == nil {
		err = retainNewFile(vol, f)
	}

	if err != nil {
		// Any other ods2/volume-layer failure (a
		// directory-lookup problem past what ResolveDirectory already
		// checked, ...) rather than a Go-level bug — reported as an
		// RMS device error, not propagated as a Go error, so the
		// calling VAX program sees an ordinary (if generic) RMS$_
		// completion code instead of the whole emulator raising a
		// fault.
		return 0, found, false, nil, rmsDeviceError, 0, nil
	}

	// The creator is the new file's first accessor, so no one else can
	// have it: the access can't fail but by a Go-level error.
	mode := accessMode(fac, shr)

	a, err := vol.AccessFile(f, mode)
	if err != nil {
		return 0, found, false, nil, rmsDeviceError, 0, nil
	}

	fop, err := ctx.loadLongword(fabAddr + fabFOP)
	if err != nil {
		return 0, found, false, nil, 0, 0, err
	}

	n, t := splitEntryName(name)
	found = foundFile{
		Parsed: p, Device: spec.Device, Dirs: spec.Dirs,
		Name: n, Type: t, Version: version,
		FID: f.Header.Fid, DID: dir.Header.Fid,
	}
	found.HighVer, found.LowVer = versionsAround(dir, name, version)
	found.Superseded = replaced != nil

	// FAB$V_TMP and FAB$V_TMD: the file has no directory entry, and its name
	// no version (fop.go).
	if fop&(fopTMP|fopTMD) != 0 {
		if err := makeTemporary(dir, name, version, f, fop); err != nil {
			return 0, found, false, nil, rmsDeviceError, 0, nil
		}

		found.Version = 0
	}

	h := &FileHandle{File: f, Accessor: a, Mode: mode, Share: effectiveSharing(fac, shr), Writable: true, Access: fac,
		claim: ctx.Mounts.claimOpen(spec.Device, fileIDFrom(f.Header.Fid), fac, shr, ctx.PID)}

	return ctx.Files.Alloc(h), found, false, plan, 0, 0, nil
}

// loadFileSpecString reads the FAB$L_FNA/FAB$B_FNS pair out of the FAB at
// fabAddr: the VAX-memory address of the file-specification string, and
// its exact length (RMS file-spec strings are not NUL-terminated — see
// fabFNS's own doc comment).
func loadFileSpecString(ctx *Context, fabAddr uint32) (string, error) {
	fns, err := ctx.loadByte(fabAddr + fabFNS)
	if err != nil {
		return "", err
	}

	fna, err := ctx.loadLongword(fabAddr + fabFNA)
	if err != nil {
		return "", err
	}

	return ctx.loadFixedString(fna, int(fns))
}

// maxFixedRecord is the longest record a FIX file may have.
const maxFixedRecord = 32767

// markContiguity sets f's header's FCH$V_CONTIG for FOP CTG, or
// FCH$V_CONTIGB for CBT, when its blocks are one run. A CTG file whose
// blocks aren't is left unmarked (unconfirmed: VMS's $CREATE would have
// refused it, and ods2 gives a new file's first blocks in one run when it
// can).
func markContiguity(f *volume.File, fop uint32) error {
	var bit uint32

	switch {
	case fop&fopCTG != 0:
		bit = ondisk.FchContig
	case fop&fopCBT != 0:
		bit = ondisk.FchContigB
	default:
		return nil
	}

	if !contiguous(f.Extents) {
		return nil
	}

	return volume.UpdateHeader(f, func(h *ondisk.FileHeader, _ *ondisk.Ident) {
		h.FileCharacteristics |= bit
	})
}
