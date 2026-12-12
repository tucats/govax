package rms

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/security"
	"github.com/tucats/ods2/ondisk"
	"github.com/tucats/ods2/volume"
)

// This file is the file side of EDIT/EDT, VMS's EDT editor (internal/edt,
// internal/dclcmd/edtfiles.go; docs/planning/PHASE-166 - EDT plan and
// core.md, Decision 16), as VMS 7.1's EDT read and wrote files
// (testdata/edt166):
//
//   - EDT reads a sequential file's records as its lines. A VFC record's
//     control bytes are not part of its line; when there are two of them
//     they are the line's sequence number, a word, low byte first, as
//     EXIT /SEQUENCE writes it, unless the file is a print file, whose
//     control is carriage control. A fixed-length file is read, but EDT warns
//     that it is not standard text; a relative or indexed file has the
//     warning and nothing is read.
//   - EXIT writes a file like its input: a fixed-length input's records
//     stay fixed, of the same size, and a line of another length fails,
//     with RMS$_RSZ; a stream file stays one, of its stream format
//     (testdata/edt167b's V01). Anything else, a batch job's log among
//     them, and every file WRITE makes, has EDT's
//     own attributes: variable-length records, carriage-return carriage
//     control, and a longest record of 255; with sequence numbers, VFC
//     records with a 2-byte control field.
//   - The new file is written under the name it will have with the type
//     .TMP, and renamed when it is all written, so a failure leaves no
//     file of the name asked for. The .TMP name is what VMS's EDT named
//     when a record failed ("File name:SYS$SYSDEVICE:[EDT166]FIXED.TMP;1");
//     the rename is govax's reading of it (unconfirmed).

// EDTInput is a file EDT reads: its lines, and how the file was made.
type EDTInput struct {
	// Name is the file read: a volume file's full specification with its
	// version, or a host file's path.
	Name string
	Host bool

	// Lines are the records' text, without a VFC record's control bytes.
	Lines [][]byte

	// Sequence are the lines' sequence numbers, from a VFC file with a
	// 2-byte control field; nil for any other file.
	Sequence []uint16

	// NotText says EDT warns that the file has no standard text format: a
	// fixed-length file (whose lines are read) or one that isn't
	// sequential (whose lines aren't).
	NotText bool

	// Format is what EXIT keeps of the file in the file it writes.
	Format EDTFormat
}

// EDTFormat is the record format of a file EDT writes: EDT's own (the
// zero value), or a fixed-length or stream input's, kept by EXIT.
type EDTFormat struct {
	// FixedSize is the record size of fixed-length records, 0 for EDT's
	// variable-length ones.
	FixedSize int

	// Stream is a stream input's record format (STREAM, STREAM_LF,
	// STREAM_CR), which EXIT keeps, with carriage-return carriage
	// control and a longest record of 255 (testdata/edt167b's V01);
	// RecordFormatUndefined for none.
	Stream ondisk.RecordFormat

	// Attributes are the fixed-length input's record attributes
	// (carriage control).
	Attributes uint8
}

// EDTOutput is what EDT writes to a new file.
type EDTOutput struct {
	Lines [][]byte

	// Sequence, if not nil, gives each line's sequence number, written in
	// a 2-byte VFC control field.
	Sequence []uint16

	Format EDTFormat
}

// EDTWriteError says a file EDT was writing couldn't take a record:
// Name is the temporary file the records were going to (deleted since),
// and Err the condition (a *DCLFileError with RMS$_RSZ).
type EDTWriteError struct {
	Name string
	Err  error
}

func (e *EDTWriteError) Error() string { return "rms: writing " + e.Name + ": " + e.Err.Error() }

func (e *EDTWriteError) Unwrap() error { return e.Err }

// edtLongestRecord is the longest record EDT's own files say they hold
// (MRS=255, testdata/edt166's I03), unless a line is longer (govax's
// choice, unconfirmed: VMS's EDT may refuse it).
const edtLongestRecord = 255

// ReadEDTInput reads the file at loc for EDT. A volume file that isn't
// there is a *NotFoundError; the rest are errors as ReadRecordFile's.
func (s *Session) ReadEDTInput(loc FileLocation) (*EDTInput, error) {
	if loc.Host {
		data, err := s.readHostFile(loc.Name, ShareReaders)
		if err != nil {
			return nil, err
		}

		return &EDTInput{Name: loc.Name, Host: true, Lines: splitLines(data)}, nil
	}

	var in *EDTInput

	err := s.firstSpec(loc.Name, func(vol *volume.Volume, r resolvedSpec) error {
		matches, err := s.openMatches(vol, r.Spec, loc.Name)
		if err != nil {
			return err
		}

		switch len(matches) {
		case 0:
			return &NotFoundError{Spec: loc.Name}
		case 1:
		default:
			return &AmbiguousError{Spec: loc.Name, Count: len(matches)}
		}

		m := matches[0]
		name := r.shownFile(m)

		if _, err := s.openChecked(vol, m, security.Read, name); err != nil {
			return err
		}

		hold, err := s.holdToRead(r.Spec.Device, m, ShareReaders.shr(), name)
		if err != nil {
			return err
		}

		defer releaseRead(hold)

		in, err = readEDTRecords(hold.file, name)

		return err
	})
	if err != nil {
		return nil, fmt.Errorf("rms: reading %s: %w", loc.Name, err)
	}

	return in, nil
}

// readEDTRecords reads a volume file's records as EDT's lines.
func readEDTRecords(f *volume.File, name string) (*EDTInput, error) {
	in := &EDTInput{Name: name}
	attr := f.Header.RecordAttributes
	format := attr.Format.Record()

	// What isn't a sequential file of records is read as nothing, with
	// EDT's warning (testdata/edt166's F03: an indexed file); a directory
	// and undefined records are taken the same way (unconfirmed).
	if f.Header.IsDirectory() || attr.Format.Organization() != ondisk.OrganizationSequential ||
		format == ondisk.RecordFormatUndefined {
		in.NotText = true

		return in, nil
	}

	records, err := readVolumeRecords(f, VariableRecords, nil)
	if err != nil {
		return nil, err
	}

	if format == ondisk.RecordFormatFixed {
		// A fixed file is read with the warning, its records as they
		// are (A.6's B07), and EXIT keeps its format.
		in.NotText = true
		in.Format = EDTFormat{FixedSize: int(attr.MaxRecordSize), Attributes: attr.Attributes}
	}

	switch format {
	case ondisk.RecordFormatStreamCRLF, ondisk.RecordFormatStreamLF, ondisk.RecordFormatStreamCR:
		in.Format = EDTFormat{Stream: format}
	}

	size := 0
	if format == ondisk.RecordFormatVFC {
		size = int(attr.VfcSize)
	}

	// A print file's control field (a batch job's log, 01 8D before each
	// record) is its carriage control, not a sequence number: EDT drops
	// it (testdata/edt167c's X01).
	numbered := size == 2 && attr.Attributes&ondisk.AttrPrintCC == 0

	for _, rec := range records {
		control := rec[:min(size, len(rec))]
		rec = rec[len(control):]

		if format == ondisk.RecordFormatStreamCRLF {
			rec = bytes.TrimSuffix(rec, []byte("\n"))
		}

		in.Lines = append(in.Lines, rec)

		if numbered {
			var seq uint16
			if len(control) == 2 {
				seq = uint16(control[0]) | uint16(control[1])<<8
			}

			in.Sequence = append(in.Sequence, seq)
		}
	}

	return in, nil
}

// WriteEDTFile makes the file at loc, holding out's lines, and returns it
// as made: a volume file's full specification with the version it got.
// A volume file is written as NAME.TMP in loc's directory first and
// renamed to loc when it is all written; a line a fixed-length file can't
// take is an *EDTWriteError, the .TMP file deleted. A host file is the
// lines as host text (its sequence numbers and record format can't be
// kept).
func (s *Session) WriteEDTFile(loc FileLocation, out EDTOutput) (FileLocation, error) {
	if loc.Host {
		return loc, s.writeHostRecords(loc.Name, TextRecords, out.Lines)
	}

	rest, version := SplitVersion(loc.Name)
	nameType := NameType(rest)
	name, typ, _ := strings.Cut(nameType, ".")
	tmp := rest[:len(rest)-len(nameType)] + name + ".TMP"

	records, attr := edtRecords(out)

	// A record of the wrong size stops the write where it is: the file
	// made so far is deleted, and named in the error (A.5's F02).
	if bad := edtBadRecord(out); bad >= 0 {
		made, err := s.createVolumeRecordsAllocated(tmp, attr, records[:bad], 0, ExplicitProfile{})
		if err != nil {
			return FileLocation{}, err
		}

		_ = s.deleteVersion(made.Name)

		return FileLocation{}, &EDTWriteError{Name: made.Name, Err: newDCLFileError(made.Name, rmsRecordSize)}
	}

	if strings.EqualFold(typ, "TMP") {
		return s.createVolumeRecordsAllocated(loc.Name, attr, records, 0, ExplicitProfile{})
	}

	made, err := s.createVolumeRecordsAllocated(tmp, attr, records, 0, ExplicitProfile{})
	if err != nil {
		return FileLocation{}, err
	}

	// The new name, its version the one asked for or the next.
	target, _ := SplitVersion(made.Name)
	target = target[:len(target)-len(NameType(target))] + nameType
	if version == "" {
		version = ";"
	}

	renamed, sts, stv := s.RenameFile(made.Name, target+version)
	if sts != rmsNormal {
		_ = s.deleteVersion(made.Name)

		return FileLocation{}, &DCLFileError{Name: renamed, Status: sts, STV: stv}
	}

	return FileLocation{Name: renamed}, nil
}

// edtRecords is out's lines as records, and the new file's attributes.
func edtRecords(out EDTOutput) ([][]byte, ondisk.RecAttr) {
	records := make([][]byte, len(out.Lines))
	longest := 0

	for i, line := range out.Lines {
		longest = max(longest, len(line))
		records[i] = line
	}

	if size := out.Format.FixedSize; size > 0 {
		return records, ondisk.RecAttr{
			Format:        ondisk.RecordFormatFixed,
			Attributes:    out.Format.Attributes,
			RecordSize:    uint16(size),
			MaxRecordSize: uint16(size),
		}
	}

	if stream := out.Format.Stream; stream != ondisk.RecordFormatUndefined && out.Sequence == nil {
		return records, ondisk.RecAttr{
			Format:        stream,
			Attributes:    ratCarriageReturn,
			RecordSize:    uint16(min(longest, 0xFFFF)),
			MaxRecordSize: uint16(min(max(longest, edtLongestRecord), 0xFFFF)),
		}
	}

	attr := ondisk.RecAttr{
		Format:        ondisk.RecordFormatVariable,
		Attributes:    ratCarriageReturn,
		RecordSize:    uint16(min(longest, 0xFFFF)),
		MaxRecordSize: uint16(min(max(longest, edtLongestRecord), 0xFFFF)),
	}

	if out.Sequence != nil {
		attr.Format, attr.VfcSize = ondisk.RecordFormatVFC, 2

		for i, line := range out.Lines {
			seq := out.Sequence[i]
			records[i] = append([]byte{byte(seq), byte(seq >> 8)}, line...)
		}
	}

	return records, attr
}

// edtBadRecord is the index of the first line a fixed-length file can't
// take, -1 if there is none.
func edtBadRecord(out EDTOutput) int {
	if out.Format.FixedSize == 0 {
		return -1
	}

	for i, line := range out.Lines {
		if len(line) != out.Format.FixedSize {
			return i
		}
	}

	return -1
}

// IsEDTWriteError reports whether err is an *EDTWriteError, giving it.
func IsEDTWriteError(err error) (*EDTWriteError, bool) {
	var w *EDTWriteError
	ok := errors.As(err, &w)

	return w, ok
}

// EDTJournal is an EDT session's journal, open to write
// (internal/edt/journal.go): a sequential file of variable-length records
// with carriage-return carriage control and a longest record of 255, as
// VMS 7.1's EDT made one (testdata/edt171b's J01: RFM=VAR RAT=CR
// MRS=255). Each record goes to the disk as it is written, so that a
// session lost leaves every record it wrote; others may read it the while.
type EDTJournal struct {
	// Name is the journal's full specification, with its version.
	Name string

	s    *Session
	file *DCLFile
}

// CreateEDTJournal makes an empty journal at loc, a new version.
func (s *Session) CreateEDTJournal(loc FileLocation) (*EDTJournal, error) {
	f, err := s.OpenDCLFile(loc, DCLAccess{Write: true, ShareRead: true, Variable: true, MaxRecord: edtLongestRecord})
	if err != nil {
		return nil, err
	}

	j := &EDTJournal{Name: f.Name, s: s, file: f}
	if loc.Host {
		j.Name = loc.Name
	}

	return j, nil
}

// Append writes record at the journal's end and puts it on the disk.
func (j *EDTJournal) Append(record []byte) error {
	if sts := j.file.Put(record); sts != rmsNormal {
		return newDCLFileError(j.Name, sts)
	}

	if j.file.handle != nil {
		return j.file.handle.flushWriter()
	}

	return nil
}

// Close closes the journal, keeping it.
func (j *EDTJournal) Close() error { return j.file.Close() }

// Delete closes the journal and deletes it: this version only.
func (j *EDTJournal) Delete() error {
	if err := j.file.Close(); err != nil {
		return err
	}

	if j.file.host != nil {
		return j.s.HostContext().Delete(j.Name)
	}

	return j.s.deleteVersion(j.Name)
}

// AppendEDTJournal opens the journal at loc, a full name with its version,
// to add records at its end: a recovered session journals on into the file
// it replayed (testdata/edt171b's R02).
func (s *Session) AppendEDTJournal(loc FileLocation) (*EDTJournal, error) {
	f, err := s.OpenDCLFile(loc, DCLAccess{Append: true, ShareRead: true})
	if err != nil {
		return nil, err
	}

	j := &EDTJournal{Name: f.Name, s: s, file: f}
	if loc.Host {
		j.Name = loc.Name
	}

	return j, nil
}
