package damage

import (
	"encoding/binary"
	"fmt"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/ods2/ondisk"
)

// Disk quotas' problems (docs/planning/PHASE-164 - disk quotas.md,
// subtask 9). A volume with quotas keeps a record per owner in
// [000000]QUOTA.SYS;1: flags, the owner, its usage, its permanent quota,
// and its overdraft, 32 bytes, sixteen to a block. ANALYZE/DISK_STRUCTURE's
// stage 7 holds each record's usage to what the owner's files take
// (INCQUOTA). These make that disagree, as files made while quotas were
// off, or a crash between a file's change and its record's, would.

// offFileOwner is FH2$L_FILEOWNER, the header's owner UIC: member, then
// group.
const offFileOwner = 60

// quotaSpec is the quota file's place.
const quotaSpec = "[000000]QUOTA.SYS;1"

// GiveQuotas gives the volume in the container at path a quota file with
// every owner's usage right, as DISKQUOTA CREATE then REBUILD would: the
// volume mounted by govax's RMS, the file made and counted, and the volume
// dismounted. The volume must not be open with Open meanwhile.
func GiveQuotas(path string) error {
	mounts := rms.NewMountTable()
	if err := mounts.Mount("DUA0", path, true); err != nil {
		return err
	}

	system := security.SystemCredentials()

	err := mounts.CreateQuotaFile(system, "DUA0")
	if err == nil {
		err = mounts.RebuildQuotas(system, "DUA0")
	}

	if dErr := mounts.Dismount("DUA0"); dErr != nil && err == nil {
		err = dErr
	}

	return err
}

// editQuotaRecord finds owner's record in the quota file and changes it
// with edit, writing its block back raw. A volume without a quota file,
// or an owner without a record, is an error.
func (v *Volume) editQuotaRecord(owner uint32, edit func(r *ondisk.QuotaRecord)) error {
	n, err := v.Number(quotaSpec)
	if err != nil {
		return err
	}

	extents, err := v.Map(n)
	if err != nil {
		return err
	}

	for vbn := uint32(1); ; vbn++ {
		lbn, ok := mapLBN(extents, vbn)
		if !ok {
			return fmt.Errorf("damage: no quota record for %#x", owner)
		}

		raw, err := v.ReadLBN(lbn)
		if err != nil {
			return err
		}

		for at := 0; at+ondisk.QuotaRecordSize <= len(raw); at += ondisk.QuotaRecordSize {
			r, err := ondisk.DecodeQuotaRecord(raw[at : at+ondisk.QuotaRecordSize])
			if err != nil || !r.Active() || r.Owner.Value() != owner {
				continue
			}

			edit(&r)
			copy(raw[at:], ondisk.EncodeQuotaRecord(r))

			return v.WriteLBN(lbn, raw)
		}
	}
}

// SetQuotaUsage sets owner's usage in the quota file to usage, without
// changing any file (INCQUOTA).
func (v *Volume) SetQuotaUsage(owner, usage uint32) error {
	return v.editQuotaRecord(owner, func(r *ondisk.QuotaRecord) { r.Usage = usage })
}

// RemoveQuotaRecord frees owner's record in the quota file, its slot no
// longer in use, so that the owner's files belong to an owner with no
// record (INCQUOTA, "indicates 0 blocks used").
func (v *Volume) RemoveQuotaRecord(owner uint32) error {
	return v.editQuotaRecord(owner, func(r *ondisk.QuotaRecord) { r.Flags &^= ondisk.QuotaActive })
}

// SetOwner gives file n's header the owner UIC owner (group in the high
// word), its checksum set, charging no one: the old owner's record keeps
// the file's blocks and the new one's lacks them (INCQUOTA for each).
func (v *Volume) SetOwner(n, owner uint32) error {
	return v.EditHeader(n, func(raw []byte) {
		binary.LittleEndian.PutUint16(raw[offFileOwner:], uint16(owner))
		binary.LittleEndian.PutUint16(raw[offFileOwner+2:], uint16(owner>>16))
	})
}
