package rms

import (
	"errors"

	"github.com/tucats/ods2/ondisk"
)

// SysParse implements SYS$PARSE (docs/planning/PHASE-33 - NAM and XAB.md,
// subtask 2): it runs name processing on a FAB's file name (name.go) and
// reports the expanded specification in the FAB's NAM block, without looking
// for the file.
//
// From the RMS Reference Manual's $PARSE description. The inputs are the
// FAB's FNA/FNS, DNA/DNS, FOP's OFP bit, and NAM,
// and the NAM's ESA/ESS, NOP, and RLF. The outputs:
//
//   - the expanded string in ESA, when ESA and ESS are both nonzero, its
//     length in ESL (RMS$_ESS if it doesn't fit);
//   - the component pointers and lengths, into the expanded string;
//   - FNB's status bits;
//   - DID and DVI, and the FAB's DEV and SDC, unless NOP's SYNCHK is
//     set, after checking the device and directory exist;
//   - RSL and FID cleared.
//
// The wildcard context (WCC) names the search state $SEARCH continues
// from (search.go).
func SysParse(ctx *Context, argv []uint32) (uint32, error) {
	if len(argv) < 1 {
		return ssInsufficientArgs, nil
	}

	fab := argv[0]

	if sts, err := checkFAB(ctx, fab); err != nil || sts != 0 {
		return sts, err
	}

	ifi, err := ctx.loadWord(fab + fabIFI)
	if err != nil {
		return 0, err
	}

	if ifi != 0 {
		return fabStatus(ctx, fab, rmsInvalidIFI, 0)
	}

	nam, sts, err := fabNAMBlock(ctx, fab)
	if err != nil {
		return 0, err
	}

	if sts != 0 {
		return fabStatus(ctx, fab, sts, 0)
	}

	// With no NAM there is nowhere to report the name: only its status
	// (VMS 7.1, testdata/for81, FOR81R's first cases: FORRTL's first call).
	if nam == 0 {
		_, sts, err := ctx.expandFAB(fab, 0)
		if err != nil {
			return 0, err
		}

		if sts == 0 {
			sts = rmsNormal
		}

		return fabStatus(ctx, fab, sts, 0)
	}

	sts, stv, err := ctx.parseInto(fab, nam)
	if err != nil {
		return 0, err
	}

	return fabStatus(ctx, fab, sts, stv)
}

// parseInto is $PARSE's work, for a FAB and its NAM, both checked. It
// returns the status and STV value to report. $SEARCH's context for the
// parse is kept under the NAM's WCC.
func (ctx *Context) parseInto(fab, nam uint32) (sts, stv uint32, err error) {
	in, err := fabNames(ctx, fab, nam)
	if err != nil {
		return 0, 0, err
	}

	nop, err := ctx.loadByte(nam + namNOP)
	if err != nil {
		return 0, 0, err
	}

	// A string it can't read ends the search the NAM was in and leaves the
	// NAM's answers there: FORRTL's INQUIRE ends each search this way, then
	// reads the name $SEARCH left (testdata/for81, #479).
	if in.BadString != 0 {
		return in.BadString, 0, ctx.releaseSearch(nam)
	}

	// What a $PARSE writes starts clear; a name that isn't well formed
	// leaves it so (the oracle's PARSE case 10). The search the NAM was
	// in, if any, goes with it.
	if err := ctx.releaseSearch(nam); err != nil {
		return 0, 0, err
	}

	if err := ctx.clearNAMOutputs(nam); err != nil {
		return 0, 0, err
	}

	if in.BadRelated {
		return rmsInvalidRLF, 0, nil
	}

	names, sts := ctx.expandName(in)
	if sts != 0 {
		return sts, 0, nil
	}

	p := names[0]

	ess, err := ctx.loadByte(nam + namESS)
	if err != nil {
		return 0, 0, err
	}

	esa, err := ctx.loadLongword(nam + namESA)
	if err != nil {
		return 0, 0, err
	}

	overflow, err := ctx.storeNameString(nam, esa, ess, namESL, p.fileName)
	if err != nil {
		return 0, 0, err
	}

	if overflow {
		return rmsESSError, 0, nil
	}

	if err := ctx.storeLongword(nam+namFNB, p.FNB); err != nil {
		return 0, 0, err
	}

	if nop&nopSynChk != 0 {
		return rmsNormal, 0, nil
	}

	if p.Permanent != nil {
		return ctx.parseIndirect(fab, nam, p)
	}

	// A device that holds no files, the null device or a mailbox, is
	// parsed as itself: no directory (DID 0), its own characteristics in
	// FAB$L_DEV and FAB$L_SDC, and no search context ($SEARCH finds the
	// device itself: searchNoFiles). Unconfirmed: VMS 7.1's TYPE NL: and
	// DIRECTORY NLA0: show only that $PARSE didn't fail a plain name.
	if devChar, noFiles := ctx.notFileDevice(p.Lookup); noFiles {
		return ctx.parseNoFiles(fab, nam, p, devChar)
	}

	// A labeled tape has no directories: its name is parsed as written,
	// the default directory filled in as for a disk, and nothing checked
	// but the device (VMS 7.1: MUA1:*.*;* was MUA1:[RMS200]*.*;*, and
	// MUA1:[FOO]A.DAT kept [FOO]; testdata/rms200's R03).
	if key, ok := ctx.tapeDevice(p); ok {
		return ctx.parseNoFiles(fab, nam, p, ctx.tapeDevChar(key))
	}

	did, sts, stv := ctx.checkParsed(p)
	if sts != 0 {
		return sts, stv, nil
	}

	if err := ctx.storeDVI(nam, ctx.deviceID(p.Lookup)); err != nil {
		return 0, 0, err
	}

	if err := ctx.storeFid(nam+namDID, did); err != nil {
		return 0, 0, err
	}

	if err := ctx.storeLongword(fab+fabDEV, diskDevChar); err != nil {
		return 0, 0, err
	}

	if err := ctx.storeLongword(fab+fabSDC, diskDevChar); err != nil {
		return 0, 0, err
	}

	// A wildcard directory or a search list needs a context for $SEARCH
	// to continue; any other search starts again from the expanded string
	// each time (search.go).
	if p.FNB&(fnbWildDir|fnbSearchList) != 0 {
		return rmsNormal, 0, ctx.saveSearch(nam, names)
	}

	return rmsNormal, 0, nil
}

// parseNoFiles ends $PARSE of p, a name on a device that holds no files
// whose DEVCHAR is devChar.
func (ctx *Context) parseNoFiles(fab, nam uint32, p parsedName, devChar uint32) (uint32, uint32, error) {
	if err := ctx.storeDVI(nam, ctx.deviceID(p.Lookup)); err != nil {
		return 0, 0, err
	}

	if err := ctx.storeFid(nam+namDID, ondisk.Fid{}); err != nil {
		return 0, 0, err
	}

	if err := ctx.storeLongword(fab+fabDEV, devChar); err != nil {
		return 0, 0, err
	}

	if err := ctx.storeLongword(fab+fabSDC, devChar); err != nil {
		return 0, 0, err
	}

	return rmsNormal, 0, nil
}

// checkParsed confirms a parsed name's device is mounted and its
// directory exists, returning the directory's file ID. A wildcard
// directory's DID is the first directory a search would look in (the
// oracle's PARSE case 4, SEARCH case 9), and when there's none, zero. On
// failure it returns the status and STV to report.
func (ctx *Context) checkParsed(p parsedName) (did ondisk.Fid, sts, stv uint32) {
	vol, ok := ctx.lookupVolume(p.Lookup)
	if !ok {
		return did, ctx.refusedStatus(rmsDeviceError), ctx.refusedSTV(ssNoSuchDevice)
	}

	if p.FNB&fnbWildDir != 0 {
		if dirs := searchDirs(ctx.Identity(), vol, p); len(dirs) > 0 {
			did = dirs[0].Dir.Header.Fid
		}

		return did, 0, 0
	}

	// Each level above the directory is looked up, with a check (VMS 7.1
	// refused $PARSE a path an upper level of which gave no access, and
	// allowed one whose last level gave none: the probe's PX1 to PX3).
	dir, err := resolveChecked(ctx.Identity(), vol, p.volumeDir().names())
	if errors.Is(err, ErrNoPrivilege) {
		return did, rmsPrivilegeViolation, ssNoPriv
	}

	if err != nil {
		return did, rmsDirNotFound, ssNoSuchFile
	}

	return dir.Header.Fid, 0, 0
}

// fabStatus stores sts in FAB$L_STS and stv in FAB$L_STV, and returns
// sts.
func fabStatus(ctx *Context, fab, sts, stv uint32) (uint32, error) {
	if err := ctx.storeLongword(fab+fabSTS, sts); err != nil {
		return 0, err
	}

	if err := ctx.storeLongword(fab+fabSTV, stv); err != nil {
		return 0, err
	}

	return sts, nil
}
