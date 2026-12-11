package anldisk

import (
	"github.com/tucats/ods2/ondisk"
)

// The quota file's stages (docs/planning/PHASE-164 - disk quotas.md,
// Decision 10).
//
// A volume with disk quotas keeps, in [000000]QUOTA.SYS;1, a record per
// owner: how many blocks the owner's files take (the usage), and how many
// it may take. The file system changes the usage as files grow and
// shrink, so it can drift from the truth: quotas turned off while files
// were made, a crash. VMS's utility checks it in two stages:
//
//   - Stage 2 reads QUOTA.SYS's records into memory. A volume without one
//     is reported (OPENQUOTA, over SS$_NOSUCHFILE), and has nothing more
//     to check.
//   - Stage 7, after the headers have been read, counts what each owner's
//     files take and holds each record to it: an owner whose recorded
//     usage differs, or who owns files and has no record, is INCQUOTA, a
//     warning, "QUOTA.SYS indicates n blocks used, actual use is m blocks
//     for owner". /REPAIR sets each such record's usage to the count, and
//     adds a record for an owner without one, with the [0,0] record's
//     limits (VMS 7.1, testdata/dq164's R7A).
//
// An owner is charged as the file system charges it (ods2's
// CountOwnerUsage, which DISKQUOTA REBUILD uses): every block its files'
// headers map, and one block for each header, an extension header's
// charged to its primary header's owner. Files 1 to 3 (INDEXF.SYS,
// BITMAP.SYS, BADBLK.SYS) aren't counted, as VMS 7.1's REBUILD didn't
// count them and its ANALYZE then found nothing to say.
//
// The order of the findings is the records' order in QUOTA.SYS, then the
// owners without a record in the order of their first file's number
// (unconfirmed: VMS 7.1's run had one of each, in that order).

// ssBadQFile is SS$_BADQFILE, "invalid disk quota file format": a quota
// file stage 2 can't read (OPENQUOTA's second message; unconfirmed).
const ssBadQFile = 0x3BC

// firstCountedFile is the lowest file number whose blocks are charged to
// its owner.
const firstCountedFile = 4

// quota is stage 2: QUOTA.SYS's records, kept in s.quotas for stage 7.
func (s *scan) quota() error {
	fid, found, err := s.lookupMFD("QUOTA.SYS", 1)
	if err != nil {
		return err
	}

	if !found {
		s.report.add(Finding{Stage: 2, Ident: "OPENQUOTA", Status: ssNoSuchFile})

		return nil
	}

	records, ok, err := s.readQuotaFile(fid)
	if err != nil {
		return err
	}

	if !ok {
		s.report.add(Finding{Stage: 2, Ident: "OPENQUOTA", Status: ssBadQFile})

		return nil
	}

	s.quotas = records

	return nil
}

// readQuotaFile reads the records in use in quota file fid, in the order
// the file holds them. It reports false for a file whose header or blocks
// don't decode as a quota file's; the error is a read error.
func (s *scan) readQuotaFile(fid ondisk.Fid) ([]ondisk.QuotaRecord, bool, error) {
	lbn, ok := mapLBN(s.index, s.headerVBN(fid.Number()))
	if !ok {
		return nil, false, nil
	}

	raw, err := s.block(lbn)
	if err != nil {
		return nil, false, err
	}

	h, err := ondisk.DecodeFileHeader(raw)
	if err != nil || h.Fid.Number() != fid.Number() {
		return nil, false, nil
	}

	extents, err := h.RetrievalPointers()
	if err != nil {
		return nil, false, nil
	}

	// A quota file always has at least one record, [0,0]'s.
	records := []ondisk.QuotaRecord{}

	for vbn := uint32(1); vbn <= usedBlocks(h, mapSize(extents)); vbn++ {
		lbn, ok := mapLBN(extents, vbn)
		if !ok || lbn >= s.volumeBlocks() {
			return nil, false, nil
		}

		b, err := s.block(lbn)
		if err != nil {
			return nil, false, err
		}

		block, err := ondisk.DecodeQuotaBlock(b)
		if err != nil {
			return nil, false, nil
		}

		for _, r := range block {
			if r.Active() {
				records = append(records, r)
			}
		}
	}

	return records, true, nil
}

// ownerUsage counts what each owner's files take (see above), and the
// owners in the order of their first file's number.
func (s *scan) ownerUsage() (map[uint32]uint32, []uint32) {
	usage := map[uint32]uint32{}

	var order []uint32

	for _, n := range s.order {
		hd := s.headers[n]
		if n < firstCountedFile || hd == nil || hd.isExtension() {
			continue // an extension header is charged with its primary
		}

		owner := hd.h.Owner.Value()
		if _, seen := usage[owner]; !seen {
			order = append(order, owner)
		}

		usage[owner] += mapSize(hd.chain) + 1 + uint32(len(hd.segments))
	}

	return usage, order
}

// quotaUsage is stage 7: each record's usage held to the count, and each
// owner of files without a record reported.
func (s *scan) quotaUsage() {
	if s.quotas == nil {
		return
	}

	usage, order := s.ownerUsage()
	recorded := map[uint32]bool{}

	for _, r := range s.quotas {
		owner := r.Owner.Value()
		recorded[owner] = true

		if actual := usage[owner]; actual != r.Usage {
			s.incorrectQuota(owner, r.Usage, actual)
		}
	}

	for _, owner := range order {
		if !recorded[owner] {
			s.incorrectQuota(owner, 0, usage[owner])
		}
	}
}

// incorrectQuota reports owner's record as INCQUOTA, recorded its usage
// in QUOTA.SYS (0 for an owner without a record) and actual the count,
// and with /REPAIR corrects it.
func (s *scan) incorrectQuota(owner, recorded, actual uint32) {
	repair := Repair{Kind: SetQuotaUsage, Owner: owner, Usage: actual}

	s.offer(Finding{Stage: 7, Ident: "INCQUOTA", Args: []any{recorded, actual, s.ownerText(owner)}, Repair: repair})

	if s.opts.Repair {
		s.accept(repair)
	}
}

// ownerText is owner as a message shows it: Options.OwnerText's, or else
// in numbers, "[300,1]", as VMS 7.1 showed an owner with no name.
func (s *scan) ownerText(owner uint32) string {
	if s.opts.OwnerText != nil {
		return s.opts.OwnerText(owner)
	}

	return uicText(uint16(owner>>16), uint16(owner))
}
