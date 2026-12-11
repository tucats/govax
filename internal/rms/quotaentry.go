package rms

import (
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/ods2/ondisk"
	"github.com/tucats/ods2/volume"
)

// This file is the quota entries of a mounted volume as rms's callers see
// them (docs/planning/PHASE-164 - disk quotas.md): SHOW QUOTA today, and
// SYSMAN's DISKQUOTA commands and IO$_ACPCONTROL's quota functions next.
// Those packages don't import ods2, so an entry is a QuotaEntry here, its
// owner a plain UIC or identifier value.

// QuotaEntry is one owner's entry in a volume's quota file: its usage,
// its permanent quota, and its overdraft, in blocks.
type QuotaEntry struct {
	// Owner is the entry's UIC (group in the high word, member in the
	// low) or general identifier value.
	Owner uint32

	Usage     uint32
	PermQuota uint32
	Overdraft uint32
}

// ErrNoQuotaEntry is a quota operation on an owner without an entry, or
// the end of a wildcard's entries (SS$_NODISKQUOTA). It is ods2's error,
// so errors.Is finds it however rms reached it.
var ErrNoQuotaEntry = volume.ErrNoQuotaEntry

// quotaEntryOf is r as a QuotaEntry.
func quotaEntryOf(r ondisk.QuotaRecord) QuotaEntry {
	return QuotaEntry{Owner: r.Owner.Value(), Usage: r.Usage, PermQuota: r.PermQuota, Overdraft: r.Overdraft}
}

// ExamineQuota is owner's entry in the quota file of the volume mounted on
// device, for the process with credentials creds. Quotas that are off
// are ErrQuotaInactive, an owner without an entry ErrNoQuotaEntry. A
// process may see its own entry (its UIC's, or an identifier's it holds)
// without any access to the quota file; another owner's needs read
// access to the file (the I/O User's Reference Manual's EXA_QUOTA; VMS
// 7.1's SHOW QUOTA gave TESTER SS$_NOPRIV for [300,1]'s:
// testdata/dq164), ErrNoPrivilege otherwise. The check comes first, so a
// process without access learns nothing of whether the entry is there.
func (t *MountTable) ExamineQuota(creds security.Credentials, device string, owner uint32) (QuotaEntry, error) {
	q, err := t.QuotaFile(device)
	if err != nil {
		return QuotaEntry{}, err
	}

	vol, _ := t.Lookup(device)

	if !ownsQuotaEntry(creds, owner) && !mayReadQuotaFile(creds, vol, q) {
		return QuotaEntry{}, ErrNoPrivilege
	}

	r, ok := q.Lookup(ondisk.UicFromValue(owner))
	if !ok {
		return QuotaEntry{}, ErrNoQuotaEntry
	}

	return quotaEntryOf(r), nil
}

// ownsQuotaEntry reports whether owner's quota entry is the process's
// own: its UIC, or a general identifier it holds (unconfirmed for an
// identifier: the probe asked only as an owner of none).
func ownsQuotaEntry(creds security.Credentials, owner uint32) bool {
	if security.IsGeneral(owner) {
		return creds.Holds(owner)
	}

	return uint32(creds.UIC) == owner
}

// mayReadQuotaFile reports whether creds give read access to the quota
// file q on vol, by its header's owner, protection, and ACL.
func mayReadQuotaFile(creds security.Credentials, vol *volume.Volume, q *volume.QuotaFile) bool {
	if unchecked(creds) {
		return true
	}

	f := q.File()
	if f == nil {
		return false
	}

	return may(creds, vol, &f.Header, security.Read)
}

var (
	// ErrDuplicateQuota is an ADD for an owner with an entry already
	// (SS$_DUPDSKQUOTA), ods2's error.
	ErrDuplicateQuota = volume.ErrDuplicateQuota

	// ErrQuotaFileExists is a CREATE on a volume that has a quota file
	// already (SS$_DUPFILENAME, as VMS 7.1's second CREATE said:
	// testdata/dq164).
	ErrQuotaFileExists = volume.ErrExists
)

// mayManageQuotas reports whether creds may create, enable, disable, or
// rebuild the quota file of vol: SYSPRV, a system UIC, or the volume's
// owner (the manual's DISKQUOTA CREATE, ENABLE, DISABLE, REBUILD).
func mayManageQuotas(creds security.Credentials, vol *volume.Volume) bool {
	return creds.Has(security.PrivSYSPRV) || creds.InSystemGroup() ||
		creds.UIC == uicOf(vol.Devices[0].Home.VolumeOwner)
}

// CreateQuotaFile makes the quota file, [000000]QUOTA.SYS;1, of the volume
// mounted on device, and turns its quotas on, for the process with
// credentials creds, as DISKQUOTA CREATE: the file VMS 7.1's CREATE
// made (one block, [0,0]'s entry giving 1000 blocks and an overdraft of
// 100), owned by the process's UIC with VMS's protection. The process
// needs SYSPRV, a system UIC, or the volume's ownership, and write
// access to the MFD: ErrNoPrivilege otherwise. A volume with a quota
// file already is ErrQuotaFileExists, a read-only mount
// ErrACPWriteLocked. The file isn't charged to its owner: it is made
// before the quotas are on, and REBUILD counts it, as VMS's does.
func (t *MountTable) CreateQuotaFile(creds security.Credentials, device string) error {
	entry, err := t.quotaEntry(device)
	if err != nil {
		return err
	}

	if !entry.Writable {
		return ErrACPWriteLocked
	}

	if !unchecked(creds) {
		if !mayManageQuotas(creds, entry.Volume) {
			return ErrNoPrivilege
		}

		if _, err := directoryFor(creds, entry.Volume, nil, needChange); err != nil {
			return err
		}
	}

	if entry.quotas != nil {
		return ErrQuotaFileExists
	}

	q, err := volume.CreateQuotaFile(entry.Volume, diskUIC(creds.UIC), volume.QuotaFileProtection)
	if err != nil {
		return err
	}

	entry.setQuotas(q)

	return nil
}

// QuotaLimits are the quotas an ADD or a MODIFY gives: each only if its
// Set flag is, the others [0,0]'s for an ADD and unchanged for a MODIFY.
type QuotaLimits struct {
	PermQuota, Overdraft       uint32
	SetPermQuota, SetOverdraft bool
}

// AddQuota adds an entry for owner to the quota file of the volume
// mounted on device, for the process with credentials creds, which needs
// write access to the file (ErrNoPrivilege). Its usage is 0, its limits
// those given, [0,0]'s otherwise. Quotas that are off are
// ErrQuotaInactive, an owner with an entry ErrDuplicateQuota.
func (t *MountTable) AddQuota(creds security.Credentials, device string, owner uint32, limits QuotaLimits) (QuotaEntry, error) {
	q, err := t.QuotaFile(device)
	if err != nil {
		return QuotaEntry{}, err
	}

	vol, _ := t.Lookup(device)
	if !mayWriteQuotaFile(creds, vol, q) {
		return QuotaEntry{}, ErrNoPrivilege
	}

	perm, over := q.Defaults()
	if limits.SetPermQuota {
		perm = limits.PermQuota
	}

	if limits.SetOverdraft {
		over = limits.Overdraft
	}

	r, err := q.Add(ondisk.UicFromValue(owner), perm, over, 0)
	if err != nil {
		return QuotaEntry{}, err
	}

	return quotaEntryOf(r), nil
}

// mayWriteQuotaFile reports whether creds give write access to the quota
// file q on vol.
func mayWriteQuotaFile(creds security.Credentials, vol *volume.Volume, q *volume.QuotaFile) bool {
	if unchecked(creds) {
		return true
	}

	f := q.File()

	return f != nil && may(creds, vol, &f.Header, security.Write)
}
