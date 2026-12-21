package rms

import (
	"errors"

	"github.com/tucats/govax/internal/security"

	"github.com/tucats/ods2/ondisk"
	"github.com/tucats/ods2/volume"
)

// SysErase implements SYS$ERASE (FAB at argv[0]): it deletes the file
// the FAB names (the highest version if none is given), from the RMS
// manual's description. The FAB mustn't be open (FAB$W_IFI 0: RMS$_IFI
// otherwise, unconfirmed). A file another process has open is deleted
// when its last opener closes it (ods2 marks it for delete), but one
// open for writing is refused, RMS$_FLK (the manual's FAB$V_ERL, which
// would allow it, isn't in VMS 7.3's FAB definitions). A wildcard is
// RMS$_WLD. Only a disk file can be erased; a name the console or a
// record device stands for is RMS$_FNF (unconfirmed). The NAM's
// expanded string is written, as $OPEN writes it.
func SysErase(ctx *Context, argv []uint32) (uint32, error) {
	fabAddr := argv[0]

	ifi, err := ctx.loadWord(fabAddr + fabIFI)
	if err != nil {
		return 0, err
	}

	if ifi != 0 {
		return fabStatus(ctx, fabAddr, rmsInvalidIFI, 0)
	}

	nam, sts, err := fabNAMBlock(ctx, fabAddr)
	if err != nil {
		return 0, err
	}

	if sts != 0 {
		return fabStatus(ctx, fabAddr, sts, 0)
	}

	names, sts, err := ctx.expandFAB(fabAddr, nam)
	if err != nil {
		return 0, err
	}

	if sts != 0 {
		return fabStatus(ctx, fabAddr, sts, 0)
	}

	p := names[0]

	if nam != 0 {
		if sts, err := ctx.expandedOrESS(nam, p); err != nil || sts != 0 {
			if err != nil {
				return 0, err
			}

			return fabStatus(ctx, fabAddr, sts, 0)
		}
	}

	if p.FNB&fnbWildcard != 0 {
		return fabStatus(ctx, fabAddr, rmsWildcardError, 0)
	}

	// A tape file can't be erased: RMS$_IOP (VMS 7.1, testdata/rms200's
	// R04).
	if _, onTape := ctx.tapeDevice(p); onTape {
		return fabStatus(ctx, fabAddr, rmsIOP, 0)
	}

	found, sts, err := eraseOnVolume(ctx, p)
	if err != nil {
		return 0, err
	}

	// A directory that still has entries can't be marked for deletion
	// (VMS 7.1: testdata/lib58's erase GONE.DIR).
	if sts == rmsMarkDeleteFailed {
		return fabStatus(ctx, fabAddr, sts, ssDirNotEmpty)
	}

	if sts != 0 {
		return fabStatus(ctx, fabAddr, sts, ctx.failureSTV(sts))
	}

	ctx.countIO(1, 0)

	if nam != 0 {
		// The NAM says which file went (VMS 7.1: testdata/lnm91).
		if sts, err := ctx.fillNAM(fabAddr, nam, found, namOutputs{Resultant: true}); err != nil || sts != 0 {
			if err != nil {
				return 0, err
			}

			return fabStatus(ctx, fabAddr, sts, 0)
		}
	}

	return fabStatus(ctx, fabAddr, rmsNormal, 0)
}

// eraseOnVolume deletes the file p names, returning it, or a failure
// status.
func eraseOnVolume(ctx *Context, p parsedName) (foundFile, uint32, error) {
	var found foundFile

	spec := p.spec()

	vol, ok := ctx.lookupVolume(spec.Device)
	if !ok {
		return found, ctx.refusedStatus(rmsFileNotFound), nil
	}

	if !ctx.Mounts.Writable(spec.Device) {
		return found, rmsPrivilegeViolation, nil
	}

	// An erase changes the directory's entries (R and W, access.go), and
	// needs D on the file.
	creds := ctx.Identity()

	dir, err := resolveChecked(creds, vol, spec.Dirs)
	if err != nil {
		return found, ctx.directoryStatus(err), nil
	}

	if !needLookup.allows(creds, vol, dir) {
		return found, ctx.denied(), nil
	}

	entry, sts := lookupVersion(dir, specFileName(spec), spec.Version)
	if sts != 0 {
		return found, sts, nil
	}

	if !needChange.allows(creds, vol, dir) || !ctx.mayOpenFID(vol, entry.Fid, security.Delete) {
		return found, ctx.denied(), nil
	}

	name, typ := splitEntryName(entry.Name)
	found = foundFile{
		Parsed: p, Device: spec.Device, Dirs: spec.Dirs,
		Name: name, Type: typ, Version: entry.Version,
		FID: entry.Fid, DID: dir.Header.Fid,
	}

	// Someone writing it? A read access denying writers can't join one.
	if vol.Accessed(entry.Fid) {
		probe, err := vol.Access(entry.Fid, volume.AccessMode{NoWrite: true})
		if err != nil {
			return found, accessStatus(err), nil
		}

		if err := probe.Deaccess(); err != nil {
			return found, 0, err
		}
	}

	bm, ib, err := deviceBitmaps(dir.Device)
	if err != nil {
		return found, 0, err
	}

	if err := volume.DeleteFile(dir, entry.Name, entry.Version, bm, ib); err != nil {
		if errors.Is(err, volume.ErrDirectoryNotEmpty) {
			return found, rmsMarkDeleteFailed, nil
		}

		return found, rmsDeviceError, nil
	}

	return found, 0, flushBitmaps(bm, ib)
}

// eraseBeforeDelete marks f to be erased when it's deleted (DELETE/ERASE,
// PURGE/ERASE): the file's erase characteristic, FCH$V_ERASE, set in its
// header, which ods2's delete honors by writing zeros over each block it
// frees (VMS 7.1 left none of the probe's marker in them: testdata/vol194's
// J04 and J05). A file still open to a reader keeps the mark until its
// last close frees the blocks. What VMS writes over them isn't seen in
// the probe; zeros are unconfirmed.
func eraseBeforeDelete(f *volume.File) error {
	return volume.UpdateHeader(f, func(h *ondisk.FileHeader, _ *ondisk.Ident) {
		h.FileCharacteristics |= ondisk.FchErase
	})
}
