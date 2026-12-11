package rms

import (
	"errors"
	"fmt"

	"github.com/tucats/govax/internal/security"
	"github.com/tucats/ods2/ondisk"
	"github.com/tucats/ods2/volume"
)

// This file is disk quotas on a mounted volume (docs/planning/PHASE-164 -
// disk quotas.md, Decisions 3 to 5): whether a volume's quotas are on,
// and the rules that charge each owner and refuse what its quota doesn't
// allow.
//
// # On and off
//
// A volume's quota file, [000000]QUOTA.SYS;1, is kept by ods2
// (volume.QuotaFile). Quotas are on while the mount holds it open: MOUNT
// opens it whenever a volume mounted for writing has one (VMS 7.1 did so
// without /QUOTA, and after a DISABLE: testdata/dq164), MOUNT/NOQUOTA
// and DISKQUOTA DISABLE close it until ENABLE or the next mount, and
// DISMOUNT closes it. While it's open, ods2 charges every allocation on
// the volume to its file's owner through a quotaKeeper, whose Charge is
// the rules below.
//
// # The rules (A.7's items 2 to 4)
//
//   - An owner is charged a file's blocks and one block for each header.
//   - A create must fit within the permanent quota: usage plus what it
//     takes may not pass it.
//   - An extend of an open file past the permanent quota is refused the
//     first time, and that refusal marks the open: its later extends may
//     go on to the quota plus the overdraft, the last one cut to what's
//     left, and refused when nothing is. Each open starts unmarked.
//   - A file given to another owner is charged to it only if it fits its
//     quota; without room it is refused, unless the process holds
//     EXQUOTA, when the owner changes and nothing is charged.
//   - EXQUOTA lifts every limit and is still charged. A system UIC isn't
//     exempt.
//   - An owner with no entry can't be charged: what it would take is
//     refused, unless the process holds EXQUOTA, when it goes through
//     uncharged.
//   - Credits stop at 0 (volume.QuotaFile.AdjustUsage).
//
// Who asks is a QuotaRequester, the tag each operation gives ods2 (a
// File's Requester, NewFileProfile's, DirectoryOptions'): the process's
// credentials, and for an open file its overdraft mark. An operation
// with no tag is govax's own work, and is charged but never refused.

// privEXQUOTA is the EXQUOTA privilege's mask.
var privEXQUOTA = uint64(1) << vmsConst("PRV$V_EXQUOTA")

// QuotaRequester is who an operation on a volume with quotas is done for:
// the tag rms gives ods2 with each charge (volume.QuotaCharge.Requester).
// A file opened or made for writing gets one of its own, so its overdraft
// mark is that open's.
type QuotaRequester struct {
	// Creds are the process's credentials: EXQUOTA exempts it.
	Creds security.Credentials

	// overdraft is set when an extend of the open file was refused for
	// passing the permanent quota: the open's later extends may use the
	// overdraft.
	overdraft bool
}

// NewQuotaRequester is a requester for a process with credentials creds,
// its overdraft mark clear.
func NewQuotaRequester(creds security.Credentials) *QuotaRequester {
	return &QuotaRequester{Creds: creds}
}

// exempt reports whether r's charges ignore the limits: EXQUOTA, or no
// requester at all (govax's own work).
func (r *QuotaRequester) exempt() bool {
	return r == nil || r.Creds.Has(privEXQUOTA)
}

// quotaKeeper is a volume's volume.QuotaKeeper while its quotas are on:
// the rules above, over its open quota file.
//
// It also keeps the allocation lock (volumelock.go), so a volume locked
// with its quotas off has a keeper too, its file nil: that one charges
// nothing and refuses only what the lock does.
type quotaKeeper struct {
	file *volume.QuotaFile

	// locked is the mount's allocation lock.
	locked bool
}

// Charge grants what the rules allow of c and charges it.
func (k *quotaKeeper) Charge(c volume.QuotaCharge) (uint32, error) {
	req, _ := c.Requester.(*QuotaRequester)
	exempt := req.exempt()

	// The allocation lock refuses a process's new header or blocks, even
	// with EXQUOTA; a forced charge and govax's own work (no requester)
	// still go through, and so does an owner change, which allocates
	// nothing.
	if k.locked && req != nil && (c.Kind == volume.ChargeCreate || c.Kind == volume.ChargeExtend) {
		return 0, ErrAllocationLocked
	}

	if k.file == nil {
		return c.Blocks, nil
	}

	entry, ok := k.file.Lookup(c.Owner)
	if !ok {
		// Nothing to charge: allowed only to the exempt, and what can't be
		// refused.
		if exempt || c.Kind == volume.ChargeForced {
			return c.Blocks, nil
		}

		return 0, fmt.Errorf("%w: %v has no disk quota entry", volume.ErrDiskQuota, c.Owner)
	}

	usage, want := uint64(entry.Usage), uint64(c.Blocks)
	quota := uint64(entry.PermQuota)
	limit := quota + uint64(entry.Overdraft)
	refuse := fmt.Errorf("%w: %v has %d of %d blocks", volume.ErrDiskQuota, c.Owner, entry.Usage, entry.PermQuota)

	grant := c.Blocks

	switch {
	case c.Kind == volume.ChargeForced:
		// Always granted.
	case c.Kind == volume.ChargeOwner:
		if usage+want > quota {
			if !exempt {
				return 0, refuse
			}

			// EXQUOTA: the owner changes, uncharged.
			return 0, nil
		}
	case exempt:
		// Charged, never refused.
	case c.Kind == volume.ChargeExtend && req.overdraft:
		if usage+want > limit {
			if usage >= limit {
				return 0, refuse
			}

			grant = uint32(limit - usage)
		}
	case usage+want > quota:
		if c.Kind == volume.ChargeExtend {
			// The open's first extend past the quota: refused, and from
			// now on it may use the overdraft.
			req.overdraft = true
		}

		return 0, refuse
	}

	if _, err := k.file.AdjustUsage(c.Owner, int64(grant)); err != nil {
		return 0, err
	}

	return grant, nil
}

// Credit gives blocks back to owner, if it has an entry.
func (k *quotaKeeper) Credit(owner ondisk.Uic, blocks uint32) {
	if k.file == nil {
		return
	}

	if _, ok := k.file.Lookup(owner); ok {
		_, _ = k.file.AdjustUsage(owner, -int64(blocks))
	}
}

var (
	// ErrQuotaActive is an ENABLE of quotas that are on already (VMS's
	// SS$_QFACTIVE).
	ErrQuotaActive = errors.New("rms: disk quotas are already enabled on this volume")

	// ErrQuotaInactive is a quota operation on a volume whose quotas are
	// off (SS$_QFNOTACT).
	ErrQuotaInactive = errors.New("rms: disk quotas are not enabled on this volume")
)

// EnableQuotas turns on the quotas of the volume mounted on device: its
// quota file is opened and every allocation charged from now on. A
// volume without a quota file is an error wrapping volume.ErrNotFound
// (SS$_NOSUCHFILE), one whose quotas are on already ErrQuotaActive, and a
// read-only mount ErrACPWriteLocked.
func (t *MountTable) EnableQuotas(device string) error {
	entry, err := t.quotaEntry(device)
	if err != nil {
		return err
	}

	if entry.quotas != nil {
		return ErrQuotaActive
	}

	if !entry.Writable {
		return ErrACPWriteLocked
	}

	q, err := volume.OpenQuotaFile(entry.Volume)
	if err != nil {
		return err
	}

	entry.setQuotas(q)

	return nil
}

// DisableQuotas turns off the quotas of the volume mounted on device
// until EnableQuotas or the next mount: its quota file is closed, and
// nothing is charged meanwhile. Quotas that are off are ErrQuotaInactive.
func (t *MountTable) DisableQuotas(device string) error {
	entry, err := t.quotaEntry(device)
	if err != nil {
		return err
	}

	if entry.quotas == nil {
		return ErrQuotaInactive
	}

	return entry.closeQuotas()
}

// QuotasOn reports whether the volume mounted on device has its quotas
// on.
func (t *MountTable) QuotasOn(device string) bool {
	entry, err := t.quotaEntry(device)

	return err == nil && entry.quotas != nil
}

// QuotaFile is the open quota file of the volume mounted on device, while
// its quotas are on (ErrQuotaInactive otherwise): what SYSMAN's DISKQUOTA
// commands and IO$_ACPCONTROL's quota functions work on.
func (t *MountTable) QuotaFile(device string) (*volume.QuotaFile, error) {
	entry, err := t.quotaEntry(device)
	if err != nil {
		return nil, err
	}

	if entry.quotas == nil {
		return nil, ErrQuotaInactive
	}

	return entry.quotas, nil
}

// quotaEntry is device's mount.
func (t *MountTable) quotaEntry(device string) (*mountedVolume, error) {
	entry, ok := t.mounts[normalizeDeviceName(device)]
	if !ok {
		return nil, ErrACPNotMounted
	}

	return entry, nil
}

// startQuotas turns on the quotas of a volume just mounted for writing,
// if it has a quota file, as VMS's MOUNT does. A quota file that can't
// be opened (not one at all, or open already) leaves quotas off; VMS
// would say QUOTAFAIL and lock the volume against allocation
// (unconfirmed, and not done).
func (m *mountedVolume) startQuotas() {
	if !m.Writable {
		return
	}

	if q, err := volume.OpenQuotaFile(m.Volume); err == nil {
		m.setQuotas(q)
	}
}

// setQuotas makes q the volume's open quota file, and its keeper the
// device's.
func (m *mountedVolume) setQuotas(q *volume.QuotaFile) {
	m.quotas = q
	m.installKeeper()
}

// installKeeper gives the volume the keeper its state needs: one over its
// quota file while its quotas are on, one for the allocation lock while
// it is locked, and none otherwise (ods2 then charges nothing).
func (m *mountedVolume) installKeeper() {
	if m.quotas == nil && !m.allocLocked {
		m.Volume.Devices[0].Quotas = nil

		return
	}

	m.Volume.Devices[0].Quotas = &quotaKeeper{file: m.quotas, locked: m.allocLocked}
}

// closeQuotas turns the volume's quotas off: the keeper goes and the file
// is closed.
func (m *mountedVolume) closeQuotas() error {
	if m.quotas == nil {
		return nil
	}

	q := m.quotas
	m.quotas = nil
	m.installKeeper()

	return q.Close()
}
