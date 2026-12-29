package rms

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/tucats/govax/internal/isam"
	"github.com/tucats/govax/internal/security"

	"github.com/tucats/ods2/ondisk"
	odsrms "github.com/tucats/ods2/rms"
	"github.com/tucats/ods2/volume"
)

// What DUMP shows of a file (Phase 51): its blocks and its records, read
// from the volume as they are, for the console's DUMP command
// (internal/dclcmd/dump.go) to lay out.

// DumpRecord is one of a file's records: its data (a VFC record's fixed
// control left out, as DUMP/RECORD shows it) and its record's file
// address, the virtual block holding its first byte and that byte's
// offset in the block.
type DumpRecord struct {
	Data   []byte
	VBN    uint32
	Offset uint16
}

// DumpFile is one file to dump: its full name, file ID, end-of-file
// block, and allocation, and what reads its blocks and records.
type DumpFile struct {
	Name      string
	FID       string
	EndBlock  uint32
	Allocated uint32

	file *volume.File
}

// HeaderBlock is the file's primary header as the index file holds it,
// its 512 bytes, for DUMP/HEADER.
func (d *DumpFile) HeaderBlock() []byte {
	return d.file.Header.Raw()
}

// Block reads the file's virtual block vbn (from 1), whole.
func (d *DumpFile) Block(vbn uint32) ([]byte, error) {
	buf := make([]byte, ondisk.BlockSize)

	if err := d.file.ReadBlock(vbn, buf); err != nil {
		return nil, err
	}

	return buf, nil
}

// Records reads the file's records, in order, each with its address.
func (d *DumpFile) Records() ([]DumpRecord, error) {
	if isIndexed(d.file) {
		return d.indexedRecords()
	}

	r, err := odsrms.NewReader(d.file)
	if err != nil {
		return nil, err
	}

	control := 0
	if d.file.Header.RecordAttributes.Format == ondisk.RecordFormatVFC {
		control = int(d.file.Header.RecordAttributes.VfcSize)
	}

	var records []DumpRecord

	for {
		data, err := r.Next()
		if errors.Is(err, io.EOF) {
			return records, nil
		}

		if err != nil {
			return records, err
		}

		off := r.RecordOffset()
		records = append(records, DumpRecord{
			Data:   data[min(control, len(data)):],
			VBN:    uint32(off/ondisk.BlockSize) + 1,
			Offset: uint16(off % ondisk.BlockSize),
		})
	}
}

// indexedRecords is Records for an indexed file: its records by the primary
// key, each with its RFA, its bucket's VBN and its ID in the offset's place,
// as RMS's RAB$W_RFA has them (Phase 88, subtask 9; unconfirmed until round 4's
// run).
func (d *DumpFile) indexedRecords() ([]DumpRecord, error) {
	file, err := openIndexed(d.file, false)
	if err != nil {
		return nil, err
	}

	var (
		records []DumpRecord
		failed  error
	)

	err = file.Walk(0, func(e isam.Entry) bool {
		data, err := file.Record(e.RFA)
		if err != nil {
			failed = err

			return false
		}

		records = append(records, DumpRecord{Data: data, VBN: e.RFA.VBN, Offset: e.RFA.ID})

		return true
	})
	if err == nil {
		err = failed
	}

	return records, err
}

// lastUsedBlock is the "End of file block" DUMP shows for f: the last
// block holding data. A file whose header ends at a block's byte 0 shows
// the block before: VMS 7.1's DUMP/RECORD of an indexed file showed "End
// of file block 27 / Allocated 27" for a header's 28 (testdata/idx88's
// round 4), and its DUMP of SECURITY.SYS, whose header every volume VMS
// made gives as block 2, byte 0, showed 1 (testdata/vol194's S00 and
// G01). Its DUMP of a relative file so ended showed the header's 4 of 3
// (testdata/for81), so a relative file shows the header's block.
func lastUsedBlock(f *volume.File) uint32 {
	ra := f.Header.RecordAttributes
	if !isRelative(f) && ra.FirstFreeByte == 0 && ra.EndOfFileBlock > 0 {
		return ra.EndOfFileBlock - 1
	}

	return ra.EndOfFileBlock
}

// OpenDump finds the one volume file spec names, for a command that
// reads one file's blocks: the newest version unless spec gives one. A
// name with wildcards is a *DCLFileError with RMS$_WLD, and one that
// finds no file is NotFound's. DUMP itself takes wildcards (EachDump).
func (s *Session) OpenDump(spec string) (*DumpFile, error) {
	if wildName(spec) {
		name, err := s.ExpandName(spec)
		if err != nil {
			name = strings.ToUpper(spec)
		}

		return nil, newDCLFileError(name, rmsWildcardError)
	}

	var dump *DumpFile

	err := s.EachDump(spec, func(d *DumpFile) error {
		dump = d

		return nil
	})
	if err != nil {
		return nil, err
	}

	return dump, nil
}

// wildName reports whether spec, as text, has a wildcard character or a
// directory ellipsis.
func wildName(spec string) bool {
	return strings.ContainsAny(spec, "*%") || strings.Contains(spec, "...")
}

// EachDump calls visit with each volume file spec names, for DUMP, whose
// file specification "can contain the asterisk (*) and the percent sign
// (%) wildcard characters" (DCL Dictionary, DUMP): a wildcard's every
// file in the directory's order, a plain name's newest version unless
// spec gives one. A search list's first element that finds a file is the
// one read, as TYPE's. A name that finds no file is NotFound's error; an
// error from visit stops the walk.
func (s *Session) EachDump(spec string, visit func(*DumpFile) error) error {
	wild := wildName(spec)
	found := false

	err := s.firstSpec(spec, func(vol *volume.Volume, r resolvedSpec) error {
		matches, err := s.globChecked(vol, r.Spec)
		if _, denied := IsDenied(err); denied {
			return err
		}

		if err != nil || len(matches) == 0 {
			return &NotFoundError{Spec: spec}
		}

		if len(matches) > 1 && !wild {
			return &AmbiguousError{Spec: spec, Count: len(matches), Verb: "DUMP"}
		}

		for i, m := range matches {
			// Between two files the machine may be given up (yield.go).
			if i > 0 {
				s.yieldPoint()
			}

			f, err := s.openChecked(vol, m, security.Read, r.shownFile(m))
			if err != nil {
				return err
			}

			found = true

			err = visit(&DumpFile{
				Name:      r.shownFile(m),
				FID:       m.Fid.String(),
				EndBlock:  lastUsedBlock(f),
				Allocated: f.Header.RecordAttributes.HighestBlock,
				file:      f,
			})
			if err != nil {
				return &dumpVisitError{err: err}
			}
		}

		return nil
	})

	var (
		notFound *NotFoundError
		visited  *dumpVisitError
	)

	switch {
	case errors.As(err, &visited):
		return visited.err
	case err == nil && found:
		return nil
	case err == nil, errors.As(err, &notFound):
		return s.NotFound(spec)
	case s.DeniedFileError(err, spec, false) != nil:
		return s.DeniedFileError(err, spec, false)
	}

	return fmt.Errorf("dump: %w", err)
}

// dumpVisitError carries an error that EachDump's visitor returned past
// the search, which would take another kind of error for a file's.
type dumpVisitError struct{ err error }

func (e *dumpVisitError) Error() string { return e.err.Error() }
