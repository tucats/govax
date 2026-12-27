package rms

import (
	"errors"
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/security"
	"github.com/tucats/ods2/filespec"
	"github.com/tucats/ods2/ondisk"
	"github.com/tucats/ods2/volume"
)

// SysRename implements SYS$RENAME: it gives an existing file a new name,
// version, or directory -- or any mix of the three -- without copying it.
//
// # The call
//
// $RENAME takes four arguments: the old file's FAB (argv[0]), an error
// and a success completion routine (argv[1]/argv[2], which this package
// never calls -- every service here completes synchronously, and like
// SYS$OPEN and the rest it ignores them), and the new name's FAB
// (argv[3]). Each FAB names its file through FAB$L_FNA/FAB$B_FNS, resolved
// exactly as SYS$OPEN and SYS$CREATE resolve theirs (logical names, the
// SYS$DISK device, the process default directory). The completion status
// goes in the *old* FAB's STS/STV; the new FAB's are cleared.
//
// # What real RMS checks, and in what order
//
// This follows RMS's own RMS$RENAME (VMS V7.3, RMS0RENAM.MAR) step by
// step, so a program sees the same status for the same mistake:
//
//  1. Both FABs must be FABs: FAB$B_BID must say so (RMS$_FAB), and
//     FAB$B_BLN must be long enough (RMS$_BLN).
//  2. The old name is parsed. It may not contain a wildcard (RMS$_WLD) --
//     DCL's RENAME command handles wildcards itself, by searching and
//     calling $RENAME once per file -- and must name a disk (RMS$_IOP;
//     the terminal can't be renamed). Its device must be mounted
//     (RMS$_DNR), and its directory must exist (RMS$_DNF).
//  3. The old file is looked up (RMS$_FNF). No version means the highest.
//  4. The new name is parsed, under the same rules as the old one.
//  5. The two names must be on the same device (RMS$_DEV): a rename only
//     moves a directory entry, and an entry can only point at a file on
//     its own volume. "The same device" is decided after logical names
//     are translated, so two different logical names for one disk are
//     fine.
//  6. The new directory must exist (RMS$_DNF), and, when the file being
//     renamed is itself a directory, must not be that directory or lie
//     beneath it (RMS$_IDR).
//  7. The old entry is removed and the new one entered. If the enter
//     fails, the old entry is put back and RMS$_ENT returned, with the
//     file system's reason in STV (SS$_DUPFILENAME when the new name and
//     version already exist -- $RENAME never replaces a file); if even
//     putting it back fails, the file is left without a name and
//     RMS$_REENT returned. A volume mounted read-only fails the removal:
//     RMS$_RMV, STV SS$_WRITLCK.
//
// No version on the new name means the next one: one more than the
// highest version of the new name already in the new directory, or 1.
// (DCL's RENAME command is what makes the new name default to the old
// version; RMS itself doesn't.) A negative new version is treated as no
// version, as the file system does; one above 32767 is RMS$_VER. The
// volume-level rules -- what happens to the header, version limits,
// moving directories -- are ods2's volume.Rename's, which documents them.
//
// # Not implemented
//
// A search list in the old name is searched for the
// file, as SYS$OPEN does; one in the new name uses its first element, as
// SYS$CREATE does. Network (node::) names aren't supported.
func SysRename(ctx *Context, argv []uint32) (uint32, error) {
	if len(argv) < 4 {
		return ssInsufficientArgs, nil
	}

	oldFAB, newFAB := argv[0], argv[3]

	// Step 1. A bad old FAB has nowhere trustworthy to put a status; a
	// bad new FAB's status goes into the old one, like every other.
	if sts, err := checkFAB(ctx, oldFAB); err != nil || sts != 0 {
		return sts, err
	}

	if sts, err := checkFAB(ctx, newFAB); err != nil || sts != 0 {
		if err != nil {
			return 0, err
		}

		return storeStatus(ctx, oldFAB, fabSTS, fabSTV, sts)
	}

	sts, stv, err := renameFile(ctx, oldFAB, newFAB)
	if err != nil {
		return 0, err
	}

	if err := ctx.storeLongword(oldFAB+fabSTS, sts); err != nil {
		return 0, err
	}

	if err := ctx.storeLongword(oldFAB+fabSTV, stv); err != nil {
		return 0, err
	}

	return sts, nil
}

// renameSide is one of $RENAME's two names, resolved: the volume it's on,
// the device as the caller named it (after translation), and the parsed
// specification.
type renameSide struct {
	vol  *volume.Volume
	spec filespec.Spec

	// index is which element of a search list it came from.
	index int
}

// renameFile does SysRename's work once both FABs have checked out,
// returning the RMS status and STV to report: RMS$_NORMAL on success. err
// is a VAX memory access failure. Each FAB's NAM, if it has one, is told
// its name, as $OPEN's is (VMS 7.1: testdata/lnm91).
func renameFile(ctx *Context, oldFAB, newFAB uint32) (sts, stv uint32, err error) {
	// Each name goes through name processing with its FAB's default name
	// and related file (docs/planning/PHASE-33 - NAM and XAB.md).
	oldNam, oldNames, sts, err := renameNames(ctx, oldFAB)
	if err != nil || sts != 0 {
		return sts, sts, err
	}

	newNam, newNames, sts, err := renameNames(ctx, newFAB)
	if err != nil || sts != 0 {
		return sts, sts, err
	}

	// A file on a labeled tape keeps its name: RMS$_IOP (VMS 7.1,
	// testdata/rms200's R04).
	if _, onTape := ctx.tapeDevice(oldNames[0]); onTape {
		return rmsIOP, 0, nil
	}

	done, sts, stv := renameSpecs(ctx, resolvedNames(oldNames), resolvedNames(newNames))

	// A rename the protection refused found the old file: its NAM has
	// the file's resultant name, the new one's none.
	if sts != rmsNormal && stv == ssNoPriv && done.OldName != "" && oldNam != 0 {
		name, typ := splitEntryName(done.OldName)
		found := foundFile{
			Parsed: oldNames[done.oldIndex], Device: done.oldDevice,
			Name: name, Type: typ, Version: done.OldVersion, FID: done.Fid, DID: done.oldDID,
		}

		if s, err := ctx.fillNAM(oldFAB, oldNam, found, namOutputs{Resultant: true}); err != nil || s != 0 {
			return s, 0, err
		}
	}

	if sts != rmsNormal {
		return sts, stv, nil
	}

	oldName, oldType := splitEntryName(done.OldName)
	newName, newType := splitEntryName(done.Name)

	for _, side := range []struct {
		fab, nam uint32
		found    foundFile
	}{
		{oldFAB, oldNam, foundFile{
			Parsed: oldNames[done.oldIndex], Device: done.oldDevice,
			Name: oldName, Type: oldType, Version: done.OldVersion, FID: done.Fid, DID: done.oldDID,
		}},
		{newFAB, newNam, foundFile{
			Parsed: newNames[0], Device: done.oldDevice,
			Name: newName, Type: newType, Version: done.Version, FID: done.Fid, DID: done.newDID,
		}},
	} {
		if side.nam == 0 {
			continue
		}

		if s, err := ctx.fillNAM(side.fab, side.nam, side.found, allOutputs); err != nil || s != 0 {
			return s, 0, err
		}
	}

	return rmsNormal, 0, nil
}

// renameNames is one FAB's NAM, or 0, and its name's expansions.
func renameNames(ctx *Context, fab uint32) (nam uint32, names []parsedName, sts uint32, err error) {
	nam, sts, err = fabNAMBlock(ctx, fab)
	if err != nil || sts != 0 {
		return 0, nil, sts, err
	}

	names, sts, err = ctx.expandFAB(fab, nam)

	return nam, names, sts, err
}

// renameDone is a finished rename: what the volume did, and what the NAMs
// are told besides.
type renameDone struct {
	volume.Renamed

	// oldIndex is which of the old name's search list elements held the
	// file, and oldDevice the device it's on.
	oldIndex  int
	oldDevice string

	// oldDID and newDID are the directories it left and went to.
	oldDID, newDID ondisk.Fid
}

// renameText is $RENAME on two file specifications, steps 2 through 7 of
// SysRename's list: the part that doesn't touch a FAB. It returns what
// was renamed (the new version, in particular, when the new name gave
// none) and the RMS status and STV, RMS$_NORMAL on success. The console's RENAME command
// (Session.Rename) calls it too, once per file, as DCL's RENAME calls
// $RENAME through LIB$RENAME_FILE.
func renameText(ctx *Context, oldText, newText string) (r renameDone, sts, stv uint32) {
	oldSpecs, sts := ctx.resolveFileSpec(oldText)
	if sts != 0 {
		return r, sts, sts
	}

	newSpecs, sts := ctx.resolveFileSpec(newText)
	if sts != 0 {
		return r, sts, sts
	}

	return renameSpecs(ctx, oldSpecs, newSpecs)
}

// renameSpecs is renameText once both names are resolved.
func renameSpecs(ctx *Context, oldSpecs, newSpecs []resolvedSpec) (r renameDone, sts, stv uint32) {
	// Steps 2 and 3: the old name, and the old file.
	oldSide, oldDir, oldVersion, sts := findRenameSource(ctx, oldSpecs)
	if sts == rmsPrivilegeViolation {
		return r, sts, ssNoPriv
	}

	if sts != 0 {
		return r, sts, sts
	}

	// Step 4: the new name.
	newSide, sts := parseRenameTarget(ctx, newSpecs)
	if sts != 0 {
		return r, sts, sts
	}

	newVersion, sts := parseRenameVersion(newSide.spec.Version)
	if sts != 0 {
		return r, sts, sts
	}

	// Step 5: the same device. Two device names mounted to one volume
	// are the same device; anything else -- including a new device that
	// isn't mounted at all -- isn't.
	newSide.vol, _ = ctx.lookupVolume(newSide.spec.Device)
	if newSide.vol != oldSide.vol {
		// No status value (VMS 7.1: testdata/lib58's RF other device).
		return r, rmsDeviceError, 0
	}

	// Step 6: the new directory. (The loop check is volume.Rename's.)
	creds := ctx.Identity()

	newDir, err := resolveChecked(creds, newSide.vol, newSide.spec.Dirs)
	if errors.Is(err, ErrNoPrivilege) {
		return r, rmsPrivilegeViolation, ssNoPriv
	}

	if err != nil {
		return r, rmsDirNotFound, rmsDirNotFound
	}

	// Step 7.
	if !ctx.Mounts.Writable(oldSide.spec.Device) {
		return r, rmsRemoveFailed, ssWriteLocked
	}

	// The protection (access.go): taking the old entry out needs R and W
	// on its directory and D on the file, RMS$_RMV; making the new one R
	// and W on its directory, RMS$_ENT; each with SS$_NOPRIV, as VMS 7.1
	// refused them (the probe's A.4, answer 2). When both are refused,
	// RMS$_RMV is the one reported (unconfirmed).
	//
	// The old file was found, so its NAM is told its name (VMS 7.1: the
	// probe's RB to RE).
	if entry, err := oldDir.Lookup(specFileName(oldSide.spec), oldVersion); err == nil {
		r.OldName, r.OldVersion, r.Fid = entry.Name, entry.Version, entry.Fid
		r.oldIndex, r.oldDevice, r.oldDID = oldSide.index, oldSide.spec.Device, oldDir.Header.Fid

		if !needChange.allows(creds, oldSide.vol, oldDir) || !ctx.mayOpenFID(oldSide.vol, entry.Fid, security.Delete) {
			return r, rmsRemoveFailed, ssNoPriv
		}
	}

	if !needChange.allows(creds, newSide.vol, newDir) {
		return r, rmsEnterFailed, ssNoPriv
	}

	bm, ib, err := deviceBitmaps(newDir.Device)
	if err != nil {
		return r, rmsSystemError, rmsSystemError
	}

	var renameErr error

	r.Renamed, renameErr = oldSide.vol.Rename(oldDir, specFileName(oldSide.spec), oldVersion,
		newDir, specFileName(newSide.spec), newVersion, bm, ib)
	r.oldIndex, r.oldDevice = oldSide.index, oldSide.spec.Device
	r.oldDID, r.newDID = oldDir.Header.Fid, newDir.Header.Fid

	// Whatever happened, what changed is on the disk once the bitmaps
	// are: a failed rename may still have extended a directory.
	flushErr := flushBitmaps(bm, ib)

	if renameErr != nil {
		sts, stv := renameStatus(renameErr)

		return r, sts, stv
	}

	if flushErr != nil {
		return r, rmsSystemError, rmsSystemError
	}

	ctx.countIO(1, 0) // the file system's call (iocount.go)

	return r, rmsNormal, 0
}

// findRenameSource resolves $RENAME's old name (steps 2 and 3 of
// SysRename's list), returning where it is, its directory, and its
// version (0: the highest), or the status to fail with. A search list is
// searched: the first element holding the file wins, and if none does,
// the status for the last element tried is returned (User's Manual
// §11.7), as SYS$OPEN does.
func findRenameSource(ctx *Context, specs []resolvedSpec) (renameSide, *volume.Directory, uint16, uint32) {
	sts := rmsFileNotFound
	creds := ctx.Identity()

	for i, r := range specs {
		if sts = checkRenameSpec(ctx, r.Spec, rmsFileNotFound); sts != 0 {
			return renameSide{}, nil, 0, sts
		}

		version, ok := parseOpenVersion(r.Spec.Version)
		if !ok || version > maxRenameVersion {
			return renameSide{}, nil, 0, rmsInvalidVersion
		}

		vol, ok := ctx.lookupVolume(r.Spec.Device)
		if !ok {
			sts = ctx.refusedStatus(rmsDeviceNotReady)

			continue
		}

		dir, err := resolveChecked(creds, vol, r.Spec.Dirs)
		if err == nil && !needLookup.allows(creds, vol, dir) {
			err = ErrNoPrivilege
		}

		if errors.Is(err, ErrNoPrivilege) {
			return renameSide{}, nil, 0, rmsPrivilegeViolation
		}

		if err != nil {
			sts = rmsDirNotFound

			continue
		}

		if r.Spec.Name == "" && r.Spec.Type == "" {
			sts = rmsFileNotFound

			continue
		}

		if _, err := dir.Lookup(specFileName(r.Spec), version); err != nil {
			sts = rmsFileNotFound

			continue
		}

		return renameSide{vol: vol, spec: r.Spec, index: i}, dir, version, 0
	}

	return renameSide{}, nil, 0, sts
}

// parseRenameTarget resolves $RENAME's new name (step 4), using a search
// list's first element as SYS$CREATE does.
func parseRenameTarget(ctx *Context, specs []resolvedSpec) (renameSide, uint32) {
	spec := specs[0].Spec

	if sts := checkRenameSpec(ctx, spec, rmsInvalidOperation); sts != 0 {
		return renameSide{}, sts
	}

	if spec.Name == "" && spec.Type == "" {
		return renameSide{}, rmsFileNameError
	}

	return renameSide{spec: spec}, 0
}

// checkRenameSpec applies RMS's CHECK_PARSE to one of $RENAME's names:
// no wildcards (RMS$_WLD), and not a terminal, which is onTerminal. A
// terminal as the old name has no file to find: RMS$_FNF, as VMS's
// RENAME of TTA2: and of TT: said (testdata/mu151, case T02). As the new
// name it is RMS$_IOP (govax's choice, unconfirmed).
func checkRenameSpec(ctx *Context, spec filespec.Spec, onTerminal uint32) uint32 {
	if hasWildcard(spec) {
		return rmsWildcardError
	}

	if terminal, _ := ctx.terminalDevice(spec.Device); terminal {
		return onTerminal
	}

	return 0
}

// hasWildcard reports whether spec contains any wildcard: "*" or "%" in
// any field, or "..." (spec.Recursive) in its directory.
func hasWildcard(spec filespec.Spec) bool {
	if spec.Recursive {
		return true
	}

	fields := append([]string{spec.Name, spec.Type, spec.Version}, spec.Dirs...)
	for _, f := range fields {
		if strings.ContainsAny(f, "*%") {
			return true
		}
	}

	return false
}

// maxRenameVersion is the highest version a directory entry can hold.
const maxRenameVersion = 32767

// parseRenameVersion interprets the new name's version: none (or 0, or a
// negative one, which the file system treats the same way) means the
// next version, 0 to volume.Rename; a positive one is used as given, up
// to 32767 (RMS$_VER beyond that, or for anything that isn't a number).
func parseRenameVersion(v string) (uint16, uint32) {
	if v == "" {
		return 0, 0
	}

	n, err := strconv.Atoi(v)

	switch {
	case err != nil || n > maxRenameVersion:
		return 0, rmsInvalidVersion
	case n <= 0:
		return 0, 0
	default:
		return uint16(n), 0
	}
}

// specFileName is spec's NAME.TYP as a directory entry spells it, the way
// SYS$OPEN and SYS$CREATE form it.
func specFileName(spec filespec.Spec) string {
	return spec.Name + "." + spec.Type
}

// renameStatus maps a volume.Rename failure to the RMS status and STV
// RMS's $RENAME reports for it (see SysRename's list).
func renameStatus(err error) (sts, stv uint32) {
	switch {
	case errors.Is(err, volume.ErrRenameLost):
		return rmsReenterFailed, rmsReenterFailed
	case errors.Is(err, volume.ErrDirectoryLoop):
		return rmsInvalidDirRename, rmsInvalidDirRename
	case errors.Is(err, volume.ErrCrossVolume):
		return rmsDeviceError, rmsDeviceError
	case errors.Is(err, volume.ErrNotFound):
		return rmsFileNotFound, rmsFileNotFound
	case errors.Is(err, volume.ErrExists):
		return rmsEnterFailed, ssDuplicateFileName
	case errors.Is(err, volume.ErrBadVersion):
		return rmsEnterFailed, ssBadFileVersion
	default:
		return rmsEnterFailed, rmsSystemError
	}
}

// checkFAB is RMS's NEWFAB1: it confirms fab is a FAB -- FAB$B_BID says
// so (RMS$_FAB) and FAB$B_BLN is long enough (RMS$_BLN) -- and then clears
// its STS and STV. err is a VAX memory access failure.
func checkFAB(ctx *Context, fab uint32) (uint32, error) {
	bid, err := ctx.loadByte(fab + fabBID)
	if err != nil {
		return 0, err
	}

	bln, err := ctx.loadByte(fab + fabBLN)
	if err != nil {
		return 0, err
	}

	switch {
	case bid != fabBIDValue:
		return rmsInvalidFAB, nil
	case bln < fabBLNValue:
		return rmsInvalidBLN, nil
	}

	if err := ctx.storeLongword(fab+fabSTS, 0); err != nil {
		return 0, err
	}

	return 0, ctx.storeLongword(fab+fabSTV, 0)
}
