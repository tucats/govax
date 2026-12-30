package rms

import (
	"strconv"

	"github.com/tucats/ods2/ondisk"
	"github.com/tucats/ods2/volume"
)

// SysOpen implements SYS$OPEN: given a FAB's VAX address (argv[0]), finds
// an already-existing file (as opposed to SYS$CREATE, which always makes a
// brand-new one) named by the FAB's file specification, and stores the
// resulting IFI back into the FAB's FAB$W_IFI field — the same handback
// SYS$CREATE performs (create.go), just for a file that was already there.
//
// # A quick Go note for readers new to the language
//
// Like every other handler in this package, SysOpen returns (uint32,
// error): the uint32 is what the calling VAX program sees in register R0,
// and a non-nil error means something went wrong at the Go/emulator level
// itself (for instance, fabAddr pointing at unmapped VAX memory) rather
// than an ordinary RMS-level condition — see status.go's storeStatus doc
// comment for the fuller explanation.
//
// # What's genuinely new here versus SYS$CREATE
//
// Console handling, logical-name translation, and file-spec parsing all
// mirror SysCreate's own doc comment (create.go) exactly, since a file
// spec is resolved the same way regardless of which service is asking —
// see that function's comments for the fuller explanation of each. The one
// thing this function does that SysCreate never needs to is honor
// FAB$B_FAC's PUT/UPD bits (fab.go's facPut/facUpd) to decide whether the
// file it just found also needs arming for writing
// (volume.File.OpenForWrite) — SYS$CONNECT (connect.go's armForFAC) is
// what later actually constructs the Reader/Writer for record-by-record
// access, but it can only succeed at that for a file already armed this
// way, exactly mirroring how SYS$CREATE's own createOnVolume arms a
// brand-new file for writing via volume.Volume.CreateFile internally.
func SysOpen(ctx *Context, argv []uint32) (uint32, error) {
	fabAddr := argv[0]

	fac, err := ctx.loadByte(fabAddr + fabFAC)
	if err != nil {
		return 0, err
	}

	// A FAB that asks for no access is opened for GET.
	asked := fac
	fac = facAccess(fac, facGet)

	shr, err := ctx.loadByte(fabAddr + fabSHR)
	if err != nil {
		return 0, err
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

	if sts := ufoSharing(fop, fac, shr); sts != 0 {
		return fabStatus(ctx, fabAddr, sts, 0)
	}

	if sts := blockSharing(fac, shr); sts != 0 {
		return fabStatus(ctx, fabAddr, sts, 0)
	}

	// FAB$V_NAM: open by the NAM's file ID, or by its directory ID and
	// the file name (namfid.go).
	if nam != 0 && fop&fopNAM != 0 {
		if sts, done, err := ctx.openByNAM(fabAddr, nam, fac, chain, xabSts, xabSTV); done || err != nil {
			return sts, err
		}
	}

	// The NAM's outputs start clear.
	if nam != 0 {
		if err := ctx.clearNAMOpenOutputs(nam); err != nil {
			return 0, err
		}
	}

	// See SysCreate for how the spec is translated and defaulted. A
	// search list opens the first element's file that exists; if none
	// does, the status for the last element tried is returned (User's
	// Manual §11.7). Each element tried is the NAM's expanded string in
	// turn.
	names, failStatus, err := ctx.expandFAB(fabAddr, nam)
	if err != nil {
		return 0, err
	}

	if failStatus != 0 {
		return fabStatus(ctx, fabAddr, failStatus, 0)
	}

	var (
		ifi   uint16
		found foundFile
		ok    bool

		// deviceName is the device a record device's or the terminal's
		// open names (for a user file open, ufo.go).
		deviceName string
	)

	for _, p := range names {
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

		// A process-permanent file is reached indirectly (ppfaccess.go).
		if p.Permanent != nil {
			return ctx.openIndirect(fabAddr, nam, p, fop, true)
		}

		// A file on a labeled tape (rmstape.go).
		if key, ok := ctx.tapeDevice(p); ok {
			return ctx.openTape(fabAddr, nam, p, key, fac, chain)
		}

		devIFI, isDevice, devStatus, devSTV, err := ctx.openRecordDevice(fabAddr, p.Lookup, p.Name+p.Type, fac)
		if err != nil {
			return 0, err
		}

		if isDevice {
			if devStatus != 0 {
				return fabStatus(ctx, fabAddr, devStatus, devSTV)
			}

			if err := ctx.storeDeviceFormat(fabAddr, 0); err != nil {
				return 0, err
			}

			ifi, failStatus, deviceName = devIFI, 0, p.Lookup

			break
		}

		if ctx.isOwnTerminal(p.Lookup) {
			// FAB$L_DEV and FAB$L_SDC are $OPEN's outputs for any device
			// (RMS Reference, FAB$L_DEV), and a program that asks what
			// kind of device it has opened reads them. The record format
			// is $OPEN's to report too (storeDeviceFormat).
			for _, off := range []uint32{fabDEV, fabSDC} {
				if err := ctx.storeLongword(fabAddr+off, terminalDevChar); err != nil {
					return 0, err
				}
			}

			if err := ctx.storeDeviceFormat(fabAddr, 0); err != nil {
				return 0, err
			}

			ifi, failStatus, deviceName = ctx.Files.Alloc(&FileHandle{Console: ctx.Console, Access: fac}), 0, p.Lookup

			break
		}

		ifi, found, failStatus, err = openOnVolume(ctx, fac, shr, p)
		if err != nil {
			return 0, err
		}

		if failStatus == 0 {
			ok = true

			break
		}

		if failStatus != rmsFileNotFound && failStatus != rmsDeviceNotReady && failStatus != rmsDirNotFound {
			break
		}
	}

	if failStatus != 0 {
		return fabStatus(ctx, fabAddr, failStatus, ctx.failureSTV(failStatus))
	}

	if ok {
		if sts, err := ctx.reportOpened(fabAddr, nam, ifi, found, chain, allOutputs, xabOpen); err != nil || sts != 0 {
			if err != nil {
				return 0, err
			}

			return fabStatus(ctx, fabAddr, sts, 0)
		}

		// An indexed file's FAC then says so; a sequential file's stays 0
		// (testdata/for88's #121, testdata/for81's #421).
		if h, _ := ctx.Files.Lookup(ifi); asked&facRequests == 0 && isIndexed(h.File) {
			if err := ctx.storeByte(fabAddr+fabFAC, fac); err != nil {
				return 0, err
			}
		}
	}

	// FAB$V_UFO: the file goes to a channel instead (ufo.go).
	if fop&fopUFO != 0 {
		if !ok {
			found.Device = deviceName
		}

		return ctx.userFileOpen(fabAddr, ifi, found.Device, rmsNormal)
	}

	if err := ctx.storeWord(fabAddr+fabIFI, ifi); err != nil {
		return 0, err
	}

	return storeStatus(ctx, fabAddr, fabSTS, fabSTV, rmsNormal)
}

// openOnVolume is SysOpen's real-ODS-2-volume path: everything after
// "this isn't the process's terminal" — resolving the device to a
// mounted volume, looking the file's directory entry up by name and
// version, and opening it (openFID). It returns the new IFI and the file
// found, for the NAM.
//
// err is a genuine Go/VAX-memory-access failure to propagate unchanged,
// a nonzero failStatus is an ordinary RMS$_ failure for the caller to
// store into the FAB and return as R0, and both zero means ifi holds the
// freshly allocated handle for the now-open file.
func openOnVolume(ctx *Context, fac, shr byte, p parsedName) (ifi uint16, found foundFile, failStatus uint32, err error) {
	spec := p.spec()

	vol, ok := ctx.lookupVolumeToOpen(spec.Device)
	if !ok {
		return 0, found, ctx.unmountedStatus(spec.Device), nil
	}

	if spec.Name == "" && spec.Type == "" {
		return 0, found, rmsFileNotFound, nil
	}

	dir, err := directoryFor(ctx.Identity(), vol, spec.Dirs, needLookup)
	if err != nil {
		return 0, found, ctx.directoryStatus(err), nil
	}

	entry, sts := lookupVersion(dir, specFileName(spec), spec.Version)
	if sts != 0 {
		return 0, found, sts, nil
	}

	if ifi, sts, err = openFID(ctx, fac, shr, spec.Device, vol, entry.Fid); err != nil || sts != 0 {
		return 0, found, sts, err
	}

	name, typ := splitEntryName(entry.Name)
	found = foundFile{
		Parsed: p, Device: spec.Device, Dirs: spec.Dirs,
		Name: name, Type: typ, Version: entry.Version,
		FID: entry.Fid, DID: dir.Header.Fid,
	}

	return ifi, found, 0, nil
}

// openFID opens the file whose ID is fid on vol (mounted as device) for
// access fac with sharing shr, and allocates its IFI. The file's
// protection must give the process the access fac asks for (access.go's
// fileAccess: RMS$_PRV, SS$_NOPRIV). The file system access (sharing.go)
// arms the file for writing when fac asks to write, and fails with
// RMS$_FLK if another opener's access or sharing conflicts.
func openFID(ctx *Context, fac, shr byte, device string, vol *volume.Volume, fid ondisk.Fid) (uint16, uint32, error) {
	// Real RMS lets a program SYS$OPEN a file read-only even on a
	// read-only-mounted device — only actually asking to write is a
	// problem, unlike SYS$CREATE (create.go), which always implies
	// writing and so always has to check this.
	wantsWrite := fac&facWrite != 0
	if wantsWrite && !ctx.Mounts.Writable(device) {
		return 0, rmsPrivilegeViolation, nil
	}

	// A file ID that names no file is RMS$_FNF below, from the access.
	if !ctx.mayOpenFID(vol, fid, fileAccess(fac)) {
		return 0, ctx.denied(), nil
	}

	// The job needs one left of its open file limit.
	if sts := ctx.fileQuota(); sts != 0 {
		return 0, sts, nil
	}

	mode := accessMode(fac, shr)

	claim := ctx.Mounts.claimOpen(device, fileIDFrom(fid), fac, shr, ctx.PID)
	if claim == nil {
		ctx.lockedByOpener = true

		return 0, rmsFileLocked, nil
	}

	// A file ID that names no file (a bad FAB$V_NAM open, or a directory
	// entry pointing at a header ods2 then failed to read) is RMS$_FNF,
	// as is a file deleted while another process has it open.
	a, err := vol.Access(fid, mode)
	if err != nil {
		claim.release()

		return 0, accessStatus(err), nil
	}

	// An open for writing charges the file's growth for the process
	// (quota.go): a requester of its own, so its overdraft mark is this
	// open's.
	if mode.Write {
		a.File.Requester = NewQuotaRequester(ctx.Identity())
	}

	// A read moves the file's expiration date when it's due, as the
	// ACP's access does (acp.go, retention.go).
	if !mode.Write && ctx.Mounts.Writable(device) {
		_ = retainRead(a.File)
	}

	h := &FileHandle{File: a.File, Accessor: a, Mode: mode, Share: effectiveSharing(fac, shr), Writable: wantsWrite, Access: fac, claim: claim}
	if mode.Write {
		h.holdStreamAttributes()
	}

	ctx.countIO(ioOpenBuffered, 0)

	return ctx.Files.Alloc(h), 0, nil
}

// parseOpenVersion reads a file spec's version field (the text after
// ';', or "" if there was none) as the uint16 ods2's Directory.Lookup
// takes: no version or "0" is 0, the highest version, and a positive
// number is itself. It's for callers that want a version number; $OPEN's
// lookup (namopen.go's lookupVersion) also takes ";-n", the nth below the
// highest. Anything else reports false, and the caller's status is
// RMS$_VER.
func parseOpenVersion(v string) (uint16, bool) {
	if v == "" || v == "0" {
		return 0, true
	}

	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return 0, false
	}

	return uint16(n), true
}
