package rms

import (
	"errors"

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
	return t.AddQuotaUsage(creds, device, owner, limits, 0)
}

// AddQuotaUsage is AddQuota with the entry's usage given, as
// FIB$C_ADD_QUOTA takes its transfer block's: VMS 7.1 kept a usage of 7
// an ADD gave (testdata/dq164, round 2).
func (t *MountTable) AddQuotaUsage(creds security.Credentials, device string, owner uint32, limits QuotaLimits, usage uint32) (QuotaEntry, error) {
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

	r, err := q.Add(ondisk.UicFromValue(owner), perm, over, usage)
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

// QuotaPattern picks quota entries: Owner's, or with AllMembers every
// member of Owner's group ([g,*]), with AllGroups too every entry ([*,*],
// identifiers' included); AllGroups alone is every group's member
// Owner's ([*,m]). These are IO$_ACPCONTROL's FIB$V_ALL_MEM and ALL_GRP.
type QuotaPattern struct {
	Owner      uint32
	AllMembers bool
	AllGroups  bool
}

// selector is p as ods2's.
func (p QuotaPattern) selector() volume.QuotaSelector {
	return volume.QuotaSelector{Owner: ondisk.UicFromValue(p.Owner), AllMembers: p.AllMembers, AllGroups: p.AllGroups}
}

// QuotaChange is what ModifyQuota changes: the limits, and the usage if
// SetUsage is (FIB$V_MOD_USE).
type QuotaChange struct {
	QuotaLimits

	Usage    uint32
	SetUsage bool
}

// FindQuota is the first entry p picks in the quota file of the volume
// mounted on device, at or after context (0 to start), and the context
// past it (the entry's record number, counting from 1, as VMS 7.1's
// FIB$L_WCC), for the process with credentials creds: the entry is shown
// if it's the process's own (ExamineQuota) or the process may read the
// quota file, and is ErrNoPrivilege otherwise, so a wildcard's walk
// stops at the first entry not its own (VMS 7.1's DISKQUOTA SHOW * for
// TESTER: testdata/dq164). No entry left is ErrNoQuotaEntry, the context
// then the file's number of records, as VMS 7.1 left FIB$L_WCC.
func (t *MountTable) FindQuota(creds security.Credentials, device string, p QuotaPattern, context uint32) (QuotaEntry, uint32, error) {
	q, vol, err := t.openQuotas(device)
	if err != nil {
		return QuotaEntry{}, context, err
	}

	r, next, err := q.Find(p.selector(), context)
	if err != nil {
		return QuotaEntry{}, next, err
	}

	if !ownsQuotaEntry(creds, r.Owner.Value()) && !mayReadQuotaFile(creds, vol, q) {
		return QuotaEntry{}, context, ErrNoPrivilege
	}

	return quotaEntryOf(r), next, nil
}

// ModifyQuota changes, as change says, the first entry p picks at or
// after context, for a process with write access to the quota file
// (ErrNoPrivilege), and returns it changed with the context past it.
func (t *MountTable) ModifyQuota(creds security.Credentials, device string, p QuotaPattern, context uint32, change QuotaChange) (QuotaEntry, uint32, error) {
	q, vol, err := t.openQuotas(device)
	if err != nil {
		return QuotaEntry{}, context, err
	}

	if !mayWriteQuotaFile(creds, vol, q) {
		return QuotaEntry{}, context, ErrNoPrivilege
	}

	r, next, err := q.Modify(p.selector(), context, volume.QuotaChange{
		SetPermQuota: change.SetPermQuota, PermQuota: change.PermQuota,
		SetOverdraft: change.SetOverdraft, Overdraft: change.Overdraft,
		SetUsage: change.SetUsage, Usage: change.Usage,
	})
	if err != nil {
		return QuotaEntry{}, next, err
	}

	return quotaEntryOf(r), next, nil
}

// RemoveQuota removes the first entry p picks at or after context, for a
// process with write access to the quota file (ErrNoPrivilege), and
// returns it as it was with the context past it. [0,0]'s may be removed,
// as VMS 7.1's could.
func (t *MountTable) RemoveQuota(creds security.Credentials, device string, p QuotaPattern, context uint32) (QuotaEntry, uint32, error) {
	q, vol, err := t.openQuotas(device)
	if err != nil {
		return QuotaEntry{}, context, err
	}

	if !mayWriteQuotaFile(creds, vol, q) {
		return QuotaEntry{}, context, ErrNoPrivilege
	}

	r, next, err := q.Remove(p.selector(), context)
	if err != nil {
		return QuotaEntry{}, next, err
	}

	return quotaEntryOf(r), next, nil
}

// RebuildQuotas recounts every owner's usage on the volume mounted on
// device from its file headers, and adds an entry with [0,0]'s limits for
// each owner of files that has none, in file number order, as DISKQUOTA
// REBUILD (files 1 to 3 aren't counted, as VMS 7.1's weren't). The
// process needs write access to the quota file and SYSPRV, a system UIC,
// or the volume's ownership (ErrNoPrivilege). Quotas that are off are
// ErrQuotaInactive, and a volume without a quota file is an error
// wrapping volume.ErrNotFound (SS$_NOSUCHFILE, as VMS 7.1 said).
func (t *MountTable) RebuildQuotas(creds security.Credentials, device string) error {
	q, vol, err := t.openQuotas(device)
	if errors.Is(err, ErrQuotaInactive) {
		return t.missingQuotaFile(device)
	}

	if err != nil {
		return err
	}

	if !unchecked(creds) && (!mayManageQuotas(creds, vol) || !mayWriteQuotaFile(creds, vol, q)) {
		return ErrNoPrivilege
	}

	_, err = q.Rebuild()

	return err
}

// EnableQuotasAs is EnableQuotas for the process with credentials creds,
// which needs SYSPRV, a system UIC, or the volume's ownership
// (ErrNoPrivilege), as DISKQUOTA ENABLE and FIB$C_ENA_QUOTA.
func (t *MountTable) EnableQuotasAs(creds security.Credentials, device string) error {
	if err := t.mayManage(creds, device); err != nil {
		return err
	}

	return t.EnableQuotas(device)
}

// EnableQuotaFileAs is EnableQuotasAs with the quota file named by its
// file ID, as FIB$C_ENA_QUOTA names it with FIB$W_FID. A zero file ID is
// ErrACPNoSuchFile (VMS 7.1's ENA_QUOTA said SS$_NOSUCHFILE to a FIB
// without one: testdata/dq164, round 2), and so is one that isn't the
// volume's [000000]QUOTA.SYS, the only quota file govax opens
// (unconfirmed). The privilege and whether the quotas are on already are
// checked first (unconfirmed: the order).
func (t *MountTable) EnableQuotaFileAs(creds security.Credentials, device string, fid FileID) error {
	if err := t.mayManage(creds, device); err != nil {
		return err
	}

	if t.QuotasOn(device) {
		return ErrQuotaActive
	}

	if fid.Num == 0 {
		return ErrACPNoSuchFile
	}

	entry, err := t.quotaEntry(device)
	if err != nil {
		return err
	}

	q, err := volume.OpenQuotaFile(entry.Volume)
	if errors.Is(err, volume.ErrNotFound) {
		return ErrACPNoSuchFile
	} else if err != nil {
		return err
	}

	same := q.Fid() == fid.toOds2()
	if err := q.Close(); err != nil {
		return err
	}

	if !same {
		return ErrACPNoSuchFile
	}

	return t.EnableQuotas(device)
}

// DisableQuotasAs is DisableQuotas for the process with credentials
// creds, by EnableQuotasAs's rule.
func (t *MountTable) DisableQuotasAs(creds security.Credentials, device string) error {
	if err := t.mayManage(creds, device); err != nil {
		return err
	}

	return t.DisableQuotas(device)
}

// mayManage is nil if creds may enable or disable the quotas of the
// volume mounted on device.
func (t *MountTable) mayManage(creds security.Credentials, device string) error {
	entry, err := t.quotaEntry(device)
	if err != nil {
		return err
	}

	if !unchecked(creds) && !mayManageQuotas(creds, entry.Volume) {
		return ErrNoPrivilege
	}

	return nil
}

// missingQuotaFile is why a REBUILD of the volume mounted on device, its
// quotas off, fails: with no quota file, an error wrapping
// volume.ErrNotFound (VMS 7.1's REBUILD said NOSUCHFILE where its SHOW
// and ADD said QFNOTACT); with one, ErrQuotaInactive (unconfirmed).
func (t *MountTable) missingQuotaFile(device string) error {
	entry, err := t.quotaEntry(device)
	if err != nil {
		return err
	}

	q, err := volume.OpenQuotaFile(entry.Volume)
	if errors.Is(err, volume.ErrNotFound) {
		return err
	}

	if err == nil {
		_ = q.Close()
	}

	return ErrQuotaInactive
}

// openQuotas is the open quota file of the volume mounted on device, and
// the volume; ErrQuotaInactive while its quotas are off.
func (t *MountTable) openQuotas(device string) (*volume.QuotaFile, *volume.Volume, error) {
	entry, err := t.quotaEntry(device)
	if err != nil {
		return nil, nil, err
	}

	if entry.quotas == nil {
		return nil, nil, ErrQuotaInactive
	}

	return entry.quotas, entry.Volume, nil
}

// ErrQuotaFileMissing is ENABLE or REBUILD on a volume without a quota
// file (SS$_NOSUCHFILE): ods2's not-found error, under which those wrap
// their failure.
var ErrQuotaFileMissing = volume.ErrNotFound

// QuotaStatus is the system status of one of the quota operations'
// errors, as VMS 7.1's DISKQUOTA commands and SHOW QUOTA gave them
// (testdata/dq164), SS$_BADPARAM for one not of this file's kinds.
func QuotaStatus(err error) uint32 {
	for _, s := range []struct {
		err    error
		symbol string
	}{
		{ErrQuotaInactive, "SS$_QFNOTACT"},
		{ErrQuotaActive, "SS$_QFACTIVE"},
		{ErrNoQuotaEntry, "SS$_NODISKQUOTA"},
		{ErrDuplicateQuota, "SS$_DUPDSKQUOTA"},
		{ErrQuotaFileExists, "SS$_DUPFILENAME"},
		{ErrQuotaFileMissing, "SS$_NOSUCHFILE"},
		{ErrACPNoSuchFile, "SS$_NOSUCHFILE"},
		{ErrNoPrivilege, "SS$_NOPRIV"},
		{ErrACPWriteLocked, "SS$_WRITLCK"},
		{ErrAllocationLocked, "SS$_WRITLCK"},
		{ErrACPNotMounted, "SS$_DEVNOTMOUNT"},
		{volume.ErrBadQuotaFile, "SS$_BADQFILE"},
	} {
		if errors.Is(err, s.err) {
			return vmsConst(s.symbol)
		}
	}

	return vmsConst("SS$_BADPARAM")
}
