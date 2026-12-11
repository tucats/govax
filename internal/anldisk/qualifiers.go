package anldisk

import (
	"bytes"
	"strings"

	"github.com/tucats/ods2/ondisk"
)

// The checks three qualifiers add: /RECORD_ATTRIBUTES (BAD_RECATTR's
// repair), /READ_CHECK, and /HOMEBLOCKS. VMS 7.1 took each on a clean
// volume and said nothing more of it but /HOMEBLOCKS, whose run ended with
// STARTHMSCAN and ENDHMSCAN (the Phase 163 probe, V0C); the rest is the
// System Management Utilities manual's, and what it leaves open is
// govax's choice, unconfirmed.

// recordFormatNames are BAD_RECATTR's names for a file's record format
// (FAT$B_RTYPE's low four bits). The manual's example shows "Variable";
// the others are unconfirmed.
var recordFormatNames = map[ondisk.RecordFormat]string{
	ondisk.RecordFormatUndefined:  "Undefined",
	ondisk.RecordFormatFixed:      "Fixed",
	ondisk.RecordFormatVariable:   "Variable",
	ondisk.RecordFormatVFC:        "VFC",
	ondisk.RecordFormatStreamCRLF: "Stream",
	ondisk.RecordFormatStreamLF:   "Stream_LF",
	ondisk.RecordFormatStreamCR:   "Stream_CR",
}

// attributeNames are BAD_RECATTR's names for the record attribute bits
// (FAT$B_RATTR), lowest first: the manual's example names FORTRAN,
// implied, and non-spanned, and a bit with no meaning as "Bit 5". The
// print file name is unconfirmed, and so is treating bit 4 as having no
// meaning: later VMS versions gave it one (most significant byte first
// record control words), VMS 7.1 on a VAX none that govax knows of.
var attributeNames = [8]string{
	"FORTRAN carriage control",
	"Implied carriage control",
	"Print file carriage control",
	"Non-spanned",
	"Bit 4", "Bit 5", "Bit 6", "Bit 7",
}

// carriageControls are the three carriage control bits, of which a file
// may have one; meaningless are the bits with no name but their number.
const (
	carriageControls = ondisk.AttrFortranCC | ondisk.AttrImpliedCC | ondisk.AttrPrintCC
	meaningless      = 0xF0
)

// inconsistentAttributes says a record attribute byte is inconsistent: a
// bit with no meaning set (every file of the manual's example had bit 5),
// or more than one carriage control (unconfirmed).
func inconsistentAttributes(a uint8) bool {
	cc := a & carriageControls

	return a&meaningless != 0 || cc&(cc-1) != 0
}

// consistentAttributes is a's repair: the bits with no meaning cleared
// (the manual: "erroneous bits are cleared"), and of several carriage
// controls one kept, implied first, then FORTRAN, then print (which,
// unconfirmed).
func consistentAttributes(a uint8) uint8 {
	a &^= meaningless

	cc := a & carriageControls
	if cc&(cc-1) != 0 {
		a &^= carriageControls

		for _, keep := range []uint8{ondisk.AttrImpliedCC, ondisk.AttrFortranCC, ondisk.AttrPrintCC} {
			if cc&keep != 0 {
				a |= keep

				break
			}
		}
	}

	return a
}

// recordAttributes checks file hd's record attributes (BAD_RECATTR, an
// informational message every scan gives): the file's record format, then
// every attribute bit it has set. Only /REPAIR with /RECORD_ATTRIBUTES
// repairs it, as the manual says, which advises against it: the right
// attributes are the file's owner's to say.
func (s *scan) recordAttributes(hd *header, fid, spec string) {
	ra := hd.h.RecordAttributes
	if !inconsistentAttributes(ra.Attributes) {
		return
	}

	format, ok := recordFormatNames[ra.Format.Record()]
	if !ok {
		format = "Unknown"
	}

	var set []string

	for bit, name := range attributeNames {
		if ra.Attributes&(1<<bit) != 0 {
			set = append(set, name)
		}
	}

	var repair Repair
	if s.opts.RecordAttributes {
		repair = Repair{Kind: ClearRecordAttributes, File: hd.n, Fid: hd.h.Fid, Confirm: true}
	}

	if s.offer(Finding{Stage: 3, Ident: "BAD_RECATTR", File: hd.n,
		Args: []any{fid, spec, format, strings.Join(set, ", ")}, Repair: repair}) == AnswerYes {
		s.edit(hd, repair, func(raw []byte) {
			raw[fhRecordAttributes+1] = consistentAttributes(raw[fhRecordAttributes+1])
		})
	}
}

// readCheck is /READ_CHECK for file hd: each block its headers map read
// twice, to see the disk reads the same each time (the manual). A
// container reads the same each time, so only a block the host can't read
// fails: READCHECK, a message govax gives, its text and place (after the
// file's other stage 3 findings) unconfirmed.
func (s *scan) readCheck(hd *header, fid, spec string) {
	first := make([]byte, ondisk.BlockSize)
	again := make([]byte, ondisk.BlockSize)

	vbn := uint32(1)

	for _, x := range hd.chain {
		for i := uint32(0); i < x.Count; i, vbn = i+1, vbn+1 {
			lbn := x.StartLBN + i

			if s.disk.ReadBlock(lbn, first) != nil || s.disk.ReadBlock(lbn, again) != nil || !bytes.Equal(first, again) {
				s.report.add(Finding{Stage: 3, Ident: "READCHECK", File: hd.n, Args: []any{fid, spec, vbn, lbn}})

				return
			}
		}
	}
}

// homeBlocks is /HOMEBLOCKS, after the other stages: VMS 7.1 gave
// STARTHMSCAN and ENDHMSCAN after a run's messages (V0C, a scan). With
// /REPAIR, the manual says, it erases the home blocks earlier
// initializations left. govax takes a block no file claims (nor the
// blocks before the first file, the boot and home blocks' own) that is a
// valid home block for such a leftover, and writes zeros over it, with no
// message (unconfirmed: the probe's volume had none).
func (s *scan) homeBlocks() error {
	s.report.add(Finding{Stage: 9, Ident: "STARTHMSCAN", Args: []any{1}})

	if s.repairing() {
		for lbn := s.home.HomeLBN + 1; lbn < s.disk.Blocks(); lbn++ {
			if s.claims[lbn/s.cluster] > 0 {
				continue
			}

			b, err := s.block(lbn)
			if err != nil {
				return err
			}

			if isValidHome(b) {
				s.accept(Repair{Kind: EraseHomeBlock, LBN: lbn, Raw: make([]byte, ondisk.BlockSize)})
			}
		}
	}

	s.report.add(Finding{Stage: 9, Ident: "ENDHMSCAN", Args: []any{1}})

	return nil
}
