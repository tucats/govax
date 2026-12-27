package rms

import (
	"errors"
	"fmt"

	"github.com/tucats/govax/internal/anldisk"
	"github.com/tucats/govax/internal/hostlock"
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/ods2/diskimage"
	"github.com/tucats/ods2/ondisk"
	"github.com/tucats/ods2/volume"
)

// ANALYZE/DISK_STRUCTURE/REPAIR (docs/planning/PHASE-163 - ANALYZE
// DISK_STRUCTURE.md, subtask 6): internal/anldisk decides the repairs and
// carries them out through a Writer; this file is that Writer, over ods2.
//
// ods2 keeps a volume's storage and index file bitmaps in memory once
// they're opened, and each accessed file's header (Device.accessed): the
// bitmaps' changes go through those caches and are flushed at the end, a
// header written over is put in the accessed file's place, and every
// directory change is ods2's own (Directory.Insert and Remove,
// CreateDirectory), so that what govax holds stays the volume. Raw block
// writes are only for what ods2 keeps nothing of: stage 1's home blocks,
// storage control block, and index file headers (the copies written are
// the block ods2 mounted from), a header rewritten as deleted, and a
// directory block cut short.

// lostDirectoryProtection is [SYSLOST]'s protection, as VMS 7.1 made it:
// S:RWED, O:RWED, G:RE, W:E (the Phase 163 probe's ANA3 and ANA4).
const lostDirectoryProtection = 0xBA00

// lostDirectoryName is [SYSLOST]'s name in the MFD.
const lostDirectoryName = "SYSLOST.DIR"

// diskRepairer is anldisk's Writer over an ods2 volume. vol is mounted
// when first needed (the host command's volume after stage 1's raw
// writes, which a volume with a bad primary index file header needs
// before it can be mounted).
type diskRepairer struct {
	container diskimage.WritableContainer
	mount     func() (*volume.Volume, error)

	vol *volume.Volume
	dev *volume.Device
	bm  *volume.Bitmap
	ib  *volume.IndexBitmap

	syslost ondisk.Fid

	// mountQuotas, when not nil, is the mount's open quota file, if its
	// quotas are on: the one stage 7's corrections go through, since the
	// file can't be opened twice. quotas is the quota file the repairer
	// uses, and ownQuotas says the repairer opened it, to close at Flush.
	mountQuotas func() *volume.QuotaFile
	quotas      *volume.QuotaFile
	ownQuotas   bool
}

// open mounts the volume, if it isn't yet, and opens its bitmaps.
func (r *diskRepairer) open() error {
	if r.vol != nil {
		return nil
	}

	vol, err := r.mount()
	if err != nil {
		return err
	}

	dev := vol.Devices[0]

	bm, ib, err := deviceBitmaps(dev)
	if err != nil {
		return err
	}

	r.vol, r.dev, r.bm, r.ib = vol, dev, bm, ib

	return nil
}

func (r *diskRepairer) WriteBlock(lbn uint32, buf []byte) error {
	return r.container.WriteBlock(lbn, buf)
}

// WriteHeader writes a header raw. A file someone has open has its header
// held by ods2, which would write it back over the repair when the file is
// closed: it is given the header as written.
func (r *diskRepairer) WriteHeader(fid ondisk.Fid, lbn uint32, raw []byte) error {
	if err := r.container.WriteBlock(lbn, raw); err != nil {
		return err
	}

	if err := r.open(); err != nil {
		return err
	}

	if !r.vol.Accessed(fid) {
		return nil
	}

	f, err := r.vol.OpenFID(fid)
	if err != nil {
		return nil //nolint:nilerr // the header written is no longer the file's
	}

	if h, err := ondisk.DecodeFileHeader(raw); err == nil {
		f.Header = h
	}

	return nil
}

func (r *diskRepairer) MarkFree(lbn, count uint32) error {
	if err := r.open(); err != nil {
		return err
	}

	return r.bm.MarkFree(ondisk.Extent{StartLBN: lbn, Count: count})
}

func (r *diskRepairer) MarkAllocated(lbn, count uint32) error {
	if err := r.open(); err != nil {
		return err
	}

	return r.bm.MarkAllocated(ondisk.Extent{StartLBN: lbn, Count: count})
}

func (r *diskRepairer) SetIndexBit(n uint32, inUse bool) error {
	if err := r.open(); err != nil {
		return err
	}

	if inUse {
		return r.ib.MarkAllocated(n)
	}

	return r.ib.MarkFree(n)
}

func (r *diskRepairer) DeleteFile(fid ondisk.Fid) error {
	if err := r.open(); err != nil {
		return err
	}

	return volume.DeleteHeader(r.dev, fid, r.bm, r.ib)
}

func (r *diskRepairer) RemoveEntry(dir ondisk.Fid, name string, version uint16) error {
	if err := r.open(); err != nil {
		return err
	}

	d, err := r.vol.OpenDirectory(dir)
	if err != nil {
		return err
	}

	return d.Remove(name, version, r.bm, r.ib)
}

func (r *diskRepairer) InsertEntry(dir ondisk.Fid, name string, version uint16, fid ondisk.Fid) error {
	if err := r.open(); err != nil {
		return err
	}

	d, err := r.vol.OpenDirectory(dir)
	if err != nil {
		return err
	}

	return d.Insert(name, version, fid, r.bm, r.ib)
}

// LostDirectory finds [SYSLOST] in the MFD, or makes it there as VMS 7.1
// did: owned by the volume's owner (VMS's run, by SYSTEM, couldn't tell the
// two apart: unconfirmed), protected S:RWED, O:RWED, G:RE, W:E, a block
// long.
func (r *diskRepairer) LostDirectory() (ondisk.Fid, error) {
	if !r.syslost.IsZero() {
		return r.syslost, nil
	}

	if err := r.open(); err != nil {
		return ondisk.Fid{}, err
	}

	mfd, err := r.vol.OpenDirectory(ondisk.MasterFileDirectoryFid)
	if err != nil {
		return ondisk.Fid{}, err
	}

	if e, err := mfd.Lookup(lostDirectoryName, 1); err == nil {
		f, err := r.vol.OpenFID(e.Fid)
		if err != nil {
			return ondisk.Fid{}, err
		}

		if !f.Header.IsDirectory() {
			return ondisk.Fid{}, anldisk.ErrLostDirectory
		}

		r.syslost = e.Fid

		return r.syslost, nil
	} else if !errors.Is(err, volume.ErrNotFound) {
		return ondisk.Fid{}, err
	}

	owner := r.dev.Home.VolumeOwner
	protection := uint16(lostDirectoryProtection)

	d, err := r.vol.CreateDirectory(mfd, lostDirectoryName, volume.DirectoryOptions{
		Owner: &owner, Protection: &protection,
	}, r.bm, r.ib)
	if err != nil {
		return ondisk.Fid{}, err
	}

	r.syslost = d.Header.Fid

	// The directory and its entry are on the disk: its header's bitmap
	// bits go with them.
	return r.syslost, flushBitmaps(r.bm, r.ib)
}

// quotaFile is the volume's quota file: the mount's while its quotas are
// on, else opened here (and closed at Flush).
func (r *diskRepairer) quotaFile() (*volume.QuotaFile, error) {
	if r.quotas != nil {
		return r.quotas, nil
	}

	if r.mountQuotas != nil {
		if q := r.mountQuotas(); q != nil {
			r.quotas = q

			return q, nil
		}
	}

	if err := r.open(); err != nil {
		return nil, err
	}

	q, err := volume.OpenQuotaFile(r.vol)
	if err != nil {
		return nil, err
	}

	r.quotas, r.ownQuotas = q, true

	return q, nil
}

// SetQuotaUsage sets owner's usage in the quota file (INCQUOTA's repair),
// adding a record with [0,0]'s limits for an owner without one, as VMS
// 7.1's /REPAIR did (testdata/dq164, R7A).
func (r *diskRepairer) SetQuotaUsage(owner, usage uint32) error {
	q, err := r.quotaFile()
	if err != nil {
		return err
	}

	uic := ondisk.UicFromValue(owner)

	if _, ok := q.Lookup(uic); ok {
		_, _, err = q.Modify(volume.QuotaSelector{Owner: uic}, 0, volume.QuotaChange{SetUsage: true, Usage: usage})

		return err
	}

	perm, over := q.Defaults()
	_, err = q.Add(uic, perm, over, usage)

	return err
}

// Flush writes the bitmaps back, and closes a quota file the repairer
// opened.
func (r *diskRepairer) Flush() error {
	if r.ownQuotas {
		q := r.quotas
		r.quotas, r.ownQuotas = nil, false

		if err := q.Close(); err != nil {
			return err
		}
	}

	if r.vol == nil {
		return nil
	}

	return flushBitmaps(r.bm, r.ib)
}

// MayRepair says whether creds may repair the volume mounted on device, as
// VMS's utility decides before it starts (the utilities manual): the
// volume locked against change, which takes a system UIC, SYSPRV, or the
// volume's ownership (else LOCKVOL, over SS$_NOPRIV, as VMS 7.1 said to
// TESTER in the Phase 163 probe); and a volume mounted for write (else
// NOREPAIR). The error is an *anldisk.FatalError, which the command
// reports before it goes on to analyze the volume without repairing it.
func (t *MountTable) MayRepair(creds security.Credentials, device string) error {
	vol, ok := t.Lookup(device)
	if !ok {
		return fmt.Errorf("rms: %s: not mounted", normalizeDeviceName(device))
	}

	owner := uicOf(vol.Devices[0].Home.VolumeOwner)
	if !creds.InSystemGroup() && !creds.Has(security.PrivSYSPRV) && creds.UIC != owner {
		return &anldisk.FatalError{Ident: "LOCKVOL", Status: ssNoPriv}
	}

	if !t.Writable(device) {
		return &anldisk.FatalError{Ident: "NOREPAIR"}
	}

	return nil
}

// RepairDiskStructure carries out report's repairs on the volume mounted on
// device (report from AnalyzeDiskStructure with Repair set), through ods2's
// write paths. The findings are the repairs that failed, VMS's messages for
// them; the error one that stopped the rest.
func (t *MountTable) RepairDiskStructure(device string, report *anldisk.Report) ([]anldisk.Finding, error) {
	vol, ok := t.Lookup(device)
	if !ok {
		return nil, fmt.Errorf("rms: %s: not mounted", normalizeDeviceName(device))
	}

	c, ok := vol.Devices[0].Container.(diskimage.WritableContainer)
	if !ok {
		return nil, &anldisk.FatalError{Ident: "NOREPAIR"}
	}

	return report.Apply(&diskRepairer{
		container: c,
		mount:     func() (*volume.Volume, error) { return vol, nil },
		mountQuotas: func() *volume.QuotaFile {
			q, _ := t.QuotaFile(device)

			return q
		},
	})
}

// RepairContainer analyzes the volume in the container file at path, mounted
// nowhere, and repairs it (govax analyze --disk-structure --repair): the
// container opened for write, the engine's raw repairs written first, then
// the volume mounted privately for the rest. confirm, when not nil, is
// /CONFIRM's question; emit is given each finding as it is made.
func RepairContainer(path string, opts anldisk.Options) (*anldisk.Report, []anldisk.Finding, error) {
	lock, err := lockContainer(path, hostlock.TryLock)
	if err != nil {
		return nil, nil, err
	}

	defer func() { _ = lock.Close() }()

	c, err := diskimage.OpenWritable(path)
	if err != nil {
		return nil, nil, err
	}

	defer func() { _ = c.Close() }()

	opts.Repair = true

	report, err := anldisk.Analyze(c, opts)
	if err != nil {
		return nil, nil, err
	}

	failed, err := report.Apply(&diskRepairer{container: c, mount: func() (*volume.Volume, error) { return volume.Mount(c) }})

	return report, failed, err
}
