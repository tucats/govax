package rms

import (
	"fmt"

	"github.com/tucats/govax/internal/anldisk"
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/ods2/diskimage"
	"github.com/tucats/ods2/ondisk"
	"github.com/tucats/ods2/vmstime"
)

// ANALYZE/DISK_STRUCTURE (docs/planning/PHASE-163 - ANALYZE
// DISK_STRUCTURE.md): internal/anldisk checks a volume from its raw
// blocks; this file hands it a mounted volume's, as the process running
// the command may read them.
//
// govax writes its storage and index file bitmaps back after every
// operation that changes them but one: a file open for write that grows
// (an auto extension) leaves its new clusters in the bitmap cache until
// it is closed. So the caches are flushed first; then the blocks on the
// container are the volume, and the command runs while no process steps
// (Decision 4). A file open for write is still in flux: its end of file
// is moving, so it isn't checked.

// AnalyzeDiskStructure checks the volume mounted on device for creds,
// the credentials of the process asking (Decision 6): it needs read and
// write access to INDEXF.SYS and BITMAP.SYS, as the utilities manual
// says (else ANALDISK-F-OPENINDEX or OPENBITMAP, with SS$_NOPRIV), and a
// directory it may not read is skipped (NOPRIVDIRSUM). opts says when
// now is, and, for /REPAIR, the repairs to decide on (RepairDiskStructure
// carries them out); the access rules are filled in here.
//
// The error is an *anldisk.FatalError for a volume the engine can't
// analyze, or a read error.
func (t *MountTable) AnalyzeDiskStructure(creds security.Credentials, device string, opts anldisk.Options) (*anldisk.Report, error) {
	vol, ok := t.Lookup(device)
	if !ok {
		return nil, fmt.Errorf("rms: %s: not mounted", normalizeDeviceName(device))
	}

	dev := vol.Devices[0]
	both := security.Read | security.Write

	// A file open for write that has grown holds clusters ods2 has marked
	// allocated only in its bitmap cache: written back now, or the scan
	// would call them ALLOCSET (a file growing at the time, such as a
	// procedure's log, does). A volume mounted read-only has nothing
	// cached to write.
	if t.Writable(device) {
		bm, ib, err := deviceBitmaps(dev)
		if err == nil {
			err = flushBitmaps(bm, ib)
		}

		if err != nil {
			return nil, err
		}
	}

	if !may(creds, vol, &dev.IndexFile.Header, both) {
		return nil, &anldisk.FatalError{Ident: "OPENINDEX", Args: []any{1}, Status: ssNoPriv}
	}

	// BITMAP.SYS's header, for its protection: a header the engine will
	// find wrong if it can't be read here, so it is let through.
	if bitmap, err := vol.OpenFID(ondisk.BitmapFileFid); err == nil && !may(creds, vol, &bitmap.Header, both) {
		return nil, &anldisk.FatalError{Ident: "OPENBITMAP", Args: []any{1}, Status: ssNoPriv}
	}

	// An accessed file may be written to now (ods2 doesn't say which
	// accessors write): its end of file isn't checked.
	opts.OpenForWrite = vol.Accessed

	// A directory's entries are read for the walk as a wildcard search
	// would read them: with R. A header that can't be read here is the
	// engine's to report, so it is let through.
	opts.CanRead = func(fid ondisk.Fid) bool {
		dir, err := vol.OpenFID(fid)

		return err != nil || may(creds, vol, &dir.Header, security.Read)
	}

	return anldisk.Analyze(dev.Container, opts)
}

// AnalyzeContainer checks the volume in the container file at path,
// mounted nowhere: the host command's (govax analyze --disk-structure,
// Decision 5), for a volume to be checked before govax mounts it, after
// a crash. The container is opened read-only. Nothing else in this
// process has it, so no file is open for write and every directory is
// read.
func AnalyzeContainer(path string, now vmstime.VMSTime) (*anldisk.Report, error) {
	c, err := diskimage.Open(path)
	if err != nil {
		return nil, err
	}

	defer func() { _ = c.Close() }()

	return anldisk.Analyze(c, anldisk.Options{Now: now})
}
