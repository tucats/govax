package rms

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/security"
	"github.com/tucats/ods2/filespec"
	"github.com/tucats/ods2/ondisk"
	"github.com/tucats/ods2/volume"
)

// COPY with a labeled tape on one side or both (Phase 200, Decision 2).
//
// A tape file is copied record by record, as VMS's COPY copies to and
// from a record-oriented device: COPY/LOG counts records, "DUA1:[TP197]
// TP197T.TXT;1 copied to MUA0:[]TP197T.TXT;1 (8 records)" (VMS 7.1,
// testdata/tp197's F01). A disk file's undefined records go to the tape
// as its 512-byte blocks (TP197B.BIN's 2048 bytes were "4 records").

// tapeCopyInput is one file a tape COPY reads.
type tapeCopyInput struct {
	// shown is the file as a message names it, and source as
	// CopyResult's Source does.
	shown, source string

	// name is its NAME.TYPE and version its version (0 for a host file).
	name    string
	version int

	// attributes are its record attributes ($FATDEF's layout), records
	// its records.
	attributes [32]byte
	records    [][]byte

	// tape says it is a tape file, whose attributes are the ACP's.
	tape bool
}

// CopyTape is COPY of sourceText to destText where either is on a
// labeled tape (source or dest is a Tape location, Locate's): every file
// the input names (wildcards as on a disk, a host file alone) written to
// the output, which takes each one's name where it names none of its
// own. A copy to a tape writes each file at the end of the volume; one
// from a tape makes a disk or host file of its records. /TEST and
// /CONFIRM apply; the other selection qualifiers don't to a tape file.
func (s *Session) CopyTape(sourceText string, source FileLocation, destText string, dest FileLocation, opts CopyOptions) ([]CopyResult, error) {
	inputs, err := s.tapeCopyInputs(sourceText, source, opts)
	if err != nil {
		return nil, err
	}

	switch {
	case dest.Tape:
		return s.copyInputsToTape(inputs, destText, opts)
	case dest.Host:
		return s.copyInputsToHost(inputs, dest.Name, opts)
	default:
		return s.copyInputsToVolume(inputs, destText, opts)
	}
}

// tapeCopyInputs are the files COPY's input names: on a tape, a volume,
// or the host. Records are read as each is listed.
func (s *Session) tapeCopyInputs(sourceText string, source FileLocation, opts CopyOptions) ([]tapeCopyInput, error) {
	switch {
	case source.Tape:
		return s.tapeInputs(sourceText)
	case source.Host:
		in, err := s.hostTapeInput(source.Name, opts)
		if err != nil {
			return nil, err
		}

		return []tapeCopyInput{in}, nil
	}

	return s.volumeTapeInputs(sourceText, opts)
}

// tapeInputs are the tape files sourceText names.
func (s *Session) tapeInputs(sourceText string) ([]tapeCopyInput, error) {
	n, ok := s.TapeNameOf(sourceText)
	if !ok {
		return nil, fmt.Errorf("copy: %w", ErrTapeNotLabeled)
	}

	files, err := s.TapeFilesWaiting(n)
	if err != nil {
		return nil, fmt.Errorf("copy: %w", err)
	}

	inputs := make([]tapeCopyInput, 0, len(files))

	for _, e := range files {
		records, err := s.ReadTapeFile(n.Device, e)
		if err != nil {
			return nil, &InputOpenError{Spec: n.Spec(e.Name, e.Version), Status: tapeErrorStatus(err)}
		}

		inputs = append(inputs, tapeCopyInput{
			shown:      n.Spec(e.Name, e.Version),
			source:     e.Name + ";" + strconv.Itoa(e.Version),
			name:       e.Name,
			version:    e.Version,
			attributes: e.Attributes.RecordAttributes,
			records:    records,
			tape:       true,
		})
	}

	return inputs, nil
}

// volumeTapeInputs are the volume files sourceText names, with the
// selection qualifiers' choice, each checked for read access and read
// under COPY's hold.
func (s *Session) volumeTapeInputs(sourceText string, opts CopyOptions) ([]tapeCopyInput, error) {
	found, err := expandSpec(s.Logicals, sourceText, s.Default)
	if err != nil {
		return nil, fmt.Errorf("copy: %w", err)
	}

	vol, spec, err := s.mounted(found[0])
	if err != nil {
		return nil, fmt.Errorf("copy: %w", err)
	}

	matches, err := s.globChecked(vol, spec)
	if err != nil {
		return nil, fmt.Errorf("copy: %w", err)
	}

	all := len(matches)

	matches = selectMatches(vol, matches, opts.Selection)
	if all > 0 && len(matches) == 0 {
		return nil, fmt.Errorf("copy: %w", &NotFoundError{Spec: sourceText, LeftOut: true})
	}

	if len(matches) == 0 {
		return nil, fmt.Errorf("copy: %w", &NotFoundError{Spec: sourceText})
	}

	var inputs []tapeCopyInput

	for _, m := range matches {
		if strings.EqualFold(m.Type, "DIR") {
			continue
		}

		shown := found[0].shownFile(m)

		if _, err := s.openChecked(vol, m, security.Read, shown); err != nil {
			if denied, ok := IsDenied(err); ok && denied != nil {
				return nil, &InputOpenError{Spec: denied.MessageName(), Status: rmsPrivilegeViolation}
			}

			return nil, fmt.Errorf("copy: %w", err)
		}

		held, err := s.inputHold(spec.Device, m, shown)
		if err != nil {
			return nil, err
		}

		records, rerr := tapeRecordsOf(held.file)
		attr := held.file.Header.RecordAttributes

		releaseRead(held)

		if rerr != nil {
			return nil, fmt.Errorf("copy: %w", rerr)
		}

		var fat [32]byte
		copy(fat[:], ondisk.EncodeRecAttr(attr))

		inputs = append(inputs, tapeCopyInput{
			shown:      shown,
			source:     matchDisplay(m),
			name:       m.Name + "." + m.Type,
			version:    int(m.Version),
			attributes: fat,
			records:    records,
		})
	}

	return inputs, nil
}

// tapeRecordsOf are the records COPY writes to a tape of the volume
// file f: its records as RMS's $GET gives them (a VFC record with its
// control), and an undefined file's bytes in 512-byte pieces, the last
// as long as the file's end leaves it.
func tapeRecordsOf(f *volume.File) ([][]byte, error) {
	if f.Header.RecordAttributes.Format == ondisk.RecordFormatUndefined {
		var buf bytes.Buffer
		if err := copyRawTo(&buf, f); err != nil {
			return nil, err
		}

		var records [][]byte

		for data := buf.Bytes(); len(data) > 0; {
			n := min(len(data), ondisk.BlockSize)
			records = append(records, bytes.Clone(data[:n]))
			data = data[n:]
		}

		return records, nil
	}

	return readVolumeRecords(f, VariableRecords, nil)
}

// hostTapeInput is the host file path as a tape COPY's input, read as
// a copy from the host to a disk reads it: by default a text file, a
// variable-length record with carriage-return carriage control a line;
// an object file (hostRecordTypes) as its records; with /BINARY
// fixed-length 512-byte records, the last padded with zeros.
func (s *Session) hostTapeInput(path string, opts CopyOptions) (tapeCopyInput, error) {
	if err := s.hostSelected(path, opts.Selection); err != nil {
		return tapeCopyInput{}, fmt.Errorf("copy: %w", err)
	}

	data, err := s.readHostFile(path, ShareReaders)
	if err != nil {
		return tapeCopyInput{}, fmt.Errorf("copy: %w", err)
	}

	name, typ := hostBaseNameType(path)
	in := tapeCopyInput{shown: QuoteHost(path), source: path, name: name + "." + typ}

	if kind, ok := hostRecordTypes[strings.ToUpper(typ)]; ok && !opts.Binary {
		if in.records, err = hostRecords(path, data, kind); err != nil {
			return tapeCopyInput{}, fmt.Errorf("copy: %w", err)
		}

		in.attributes[0] = byte(ondisk.RecordFormatVariable)

		return in, nil
	}

	if !opts.Binary {
		in.records = splitLines(data)
		in.attributes[0], in.attributes[1] = byte(ondisk.RecordFormatVariable), byte(ondisk.AttrImpliedCC)

		return in, nil
	}

	in.attributes[0] = byte(ondisk.RecordFormatFixed)
	in.attributes[2], in.attributes[3] = 0x00, 0x02 // 512
	in.attributes[16], in.attributes[17] = 0x00, 0x02

	for len(data) > 0 {
		rec := make([]byte, ondisk.BlockSize)
		n := copy(rec, data)
		in.records = append(in.records, rec)
		data = data[n:]
	}

	return in, nil
}

// copyInputsToTape writes each input as a file on destText's tape.
func (s *Session) copyInputsToTape(inputs []tapeCopyInput, destText string, opts CopyOptions) ([]CopyResult, error) {
	dn, ok := s.TapeNameOf(destText)
	if !ok {
		return nil, fmt.Errorf("copy: %w", ErrTapeNotLabeled)
	}

	// The output takes each input's name where it names none of its own
	// (no name, or a wildcard).
	takesName := dn.Name == "" || dn.Name == "*"

	if !takesName && len(inputs) > 1 {
		return nil, &MultipleMatchesError{Spec: destText, Count: len(inputs)}
	}

	results := make([]CopyResult, 0, len(inputs))

	for _, in := range inputs {
		name, typ, _ := strings.Cut(in.name, ".")
		if !takesName {
			name = dn.Name
		}

		if dn.Type != "" && dn.Type != "*" {
			typ = dn.Type
		}

		// The output's version: its own, else the input's when it takes
		// the input's name, else none, which the message shows as ";0"
		// and the file gets as 1 (VMS 7.1's COPY to
		// MUA0:TP197_A_LONGER_NAME.TXT, testdata/tp197's F01).
		version := 0

		switch v, err := strconv.Atoi(dn.Version); {
		case err == nil && v > 0:
			version = v
		case takesName:
			version = in.version
		}

		full := dn.Spec(name+"."+typ, version)

		if !opts.Selection.Confirm.Confirm("COPY " + in.shown + " to " + full) {
			continue
		}

		if opts.Test {
			r := CopyResult{Kind: CopyTested, Source: in.source, Dest: full, SourceHost: in.shown != "" && in.shown[0] == '"'}
			results = append(results, r)
			opts.Selection.Confirm.acted(r)

			continue
		}

		fat := in.attributes
		if in.tape {
			fat[1] &^= fatNoSpan
		} else {
			fat = tapeFileAttributes(fat)
		}

		w := TapeWrite{Name: name + "." + typ, Version: version, Attributes: fat, NoExpiration: takesName}

		if _, err := s.WriteTapeFile(dn.Device, w, in.records); err != nil {
			var refused *TapeCreateError

			te := &TapeWriteError{Spec: full, Source: in.shown, Err: err}
			if errors.As(err, &refused) {
				te.Open, te.Spec = true, dn.OpenSpec(name+"."+typ, max(version, 1))
			}

			return results, fmt.Errorf("copy: %w", te)
		}

		r := CopyResult{
			Kind: CopyCopied, Source: in.source, Dest: full,
			FullSource: in.shown, FullDest: full,
			Records: len(in.records), RecordCopy: true,
		}
		results = append(results, r)
		opts.Selection.Confirm.acted(r)
	}

	return results, nil
}

// copyInputsToVolume makes each input a file on destText's volume: its
// records in a file of the tape file's record format and attributes, at
// the tape file's version unless destText gives one or that version is
// there, then the next.
func (s *Session) copyInputsToVolume(inputs []tapeCopyInput, destText string, opts CopyOptions) ([]CopyResult, error) {
	found, err := expandSpec(s.Logicals, destText, s.Default)
	if err != nil {
		return nil, fmt.Errorf("copy: %w", err)
	}

	vol, destSpec, err := s.mounted(found[0])
	if err != nil {
		return nil, fmt.Errorf("copy: %w", err)
	}

	if err := checkDestWildcards(destSpec, destText); err != nil {
		return nil, err
	}

	if len(inputs) > 1 && !destTakesInputNames(destSpec) {
		return nil, &MultipleMatchesError{Spec: destText, Count: len(inputs)}
	}

	results := make([]CopyResult, 0, len(inputs))

	for _, in := range inputs {
		inName, inType, _ := strings.Cut(in.name, ".")
		name, typ := destNameType(destSpec, ExplicitNullType(destText), inName, inType)

		spec := filespec.Spec{Device: destSpec.Device, Dirs: destSpec.Dirs, Name: name, Type: typ}

		if v := destSpec.Version; v != "" && v != "*" {
			spec.Version = v
		} else if in.version > 0 && !s.volumeFileExists(vol, destSpec, name+"."+typ) {
			spec.Version = strconv.Itoa(in.version)
		}

		if !opts.Selection.Confirm.Confirm("COPY " + in.shown + " to " + found[0].name.resultFor(spec)) {
			continue
		}

		if opts.Test {
			r := CopyResult{Kind: CopyTested, Source: in.source, Dest: spec.String()}
			results = append(results, r)
			opts.Selection.Confirm.acted(r)

			continue
		}

		attr := diskAttributes(in.attributes, in.records)

		made, err := s.createVolumeRecordsWith(spec.String(), attr, in.records, extendedAllocation(attr, in.records), opts.explicit(), tapeCopyCharacteristics(in))
		if err != nil {
			return results, fmt.Errorf("copy: %w", outputDenied(err, spec, in.shown))
		}

		madeSpec, _ := scanSpec(made.Name)

		r := CopyResult{
			Kind: CopyCopied, Source: in.source, Dest: made.Name,
			FullSource: in.shown, FullDest: found[0].name.resultFor(madeSpec),
			Records: len(in.records), RecordCopy: true,
		}
		results = append(results, r)
		opts.Selection.Confirm.acted(r)
	}

	return results, nil
}

// tapeCopyCharacteristics are the file characteristics a disk copy of
// in is given: from a tape file, the erase characteristic (FCH$V_ERASE,
// "Erase before deletion") when bit 1 of its record format is set, VAR,
// VFC, and Stream_CR, and not otherwise, as VMS 7.1's COPY gave its
// copies, thirteen files of every format (testdata/rms200's C03 and
// F01). The likely cause, unconfirmed: the tape ACP reports a file's
// characteristics with its FAT's first byte (FAT$B_RTYPE) as their
// third, whose bit 1 is FCH$V_ERASE's place. The other bits it would
// carry show nowhere VMS was seen to show them, and are left out.
func tapeCopyCharacteristics(in tapeCopyInput) uint32 {
	if !in.tape || in.attributes[0]&0x02 == 0 {
		return 0
	}

	return ondisk.FchErase
}

// volumeFileExists reports whether destSpec's directory on vol has a
// file of the name file.
func (s *Session) volumeFileExists(vol *volume.Volume, destSpec filespec.Spec, file string) bool {
	dir, _, _, err := resolveVolumeDest(s.Identity(), vol, destSpec)
	if err != nil {
		return false
	}

	_, err = dir.Lookup(file, 0)

	return err == nil
}

// diskAttributes are the record attributes of a disk file made from a
// tape file of attributes fat holding records: its format, attributes,
// control and bucket sizes, largest record, and default extension, and
// for any but fixed records the longest record as its record size (VMS
// 7.1's copy of TP197B.BIN from a tape: "Undefined, maximum 512 bytes,
// longest 2048 bytes", testdata/tp197's F01).
func diskAttributes(fat [32]byte, records [][]byte) ondisk.RecAttr {
	a, _ := ondisk.DecodeRecAttr(fat[:])

	// The copy's records may span blocks, whatever the tape's said: VMS
	// 7.1's copies of tape files had no "Non-spanned" (testdata/rms200's
	// C03, tp197's TP197R.TXT), and LONG.TXT's 300 records of 80 took
	// 49 blocks, not the 50 they would without spanning.
	attr := ondisk.RecAttr{
		Format: a.Format, Attributes: a.Attributes &^ ondisk.AttrNoSpan, RecordSize: a.RecordSize,
		BucketSize: a.BucketSize, VfcSize: a.VfcSize,
		MaxRecordSize: a.MaxRecordSize, DefaultExtend: a.DefaultExtend,
	}

	// The longest record, a VFC record's fixed control left out (VMS
	// 7.1's copy of VFC.TXT from a tape: "longest 44 bytes", its records
	// on the tape 46, testdata/rms200's C03).
	if attr.Format != ondisk.RecordFormatFixed {
		attr.RecordSize = 0

		control := 0
		if attr.Format == ondisk.RecordFormatVFC {
			control = int(attr.VfcSize)
		}

		for _, r := range records {
			attr.RecordSize = max(attr.RecordSize, uint16(min(max(len(r)-control, 0), 0xFFFF)))
		}
	}

	return attr
}

// extendedAllocation is the blocks a copy from a tape is given when its
// attributes have a default extension: the blocks its records take,
// rounded up to whole extensions, as the copy grows by them (VMS 7.1's
// copy of TPVAL.EXE, four blocks used, extend 20, was given 21, the
// cluster's rounding of 20; testdata/rms200's F01). 0 for none, the
// blocks its records take.
func extendedAllocation(attr ondisk.RecAttr, records [][]byte) uint32 {
	deq := uint64(attr.DefaultExtend)
	if deq == 0 {
		return 0
	}

	var size uint64

	for _, r := range records {
		n := uint64(len(r))

		switch attr.Format {
		case ondisk.RecordFormatVariable, ondisk.RecordFormatVFC:
			n += 2 + n&1
		case ondisk.RecordFormatFixed:
			n += n & 1
		}

		size += n
	}

	blocks := (size + ondisk.BlockSize - 1) / ondisk.BlockSize

	return uint32(min((blocks+deq-1)/deq*deq, math.MaxUint32))
}

// copyInputsToHost writes each input to the host: a file of carriage
// control as text, a line a record (as TYPE shows it), any other as its
// records' bytes one after another. The output is destPath, or the
// input's NAME.TYPE in it when it is a directory.
func (s *Session) copyInputsToHost(inputs []tapeCopyInput, destPath string, opts CopyOptions) ([]CopyResult, error) {
	isDir := destIsDirectory(destPath)

	if len(inputs) > 1 && !isDir {
		return nil, fmt.Errorf("copy: %w", &MultipleMatchesError{Spec: destPath, Count: len(inputs)})
	}

	results := make([]CopyResult, 0, len(inputs))

	for _, in := range inputs {
		out := destPath
		if isDir {
			out = filepath.Join(destPath, in.name)
		}

		if !opts.Selection.Confirm.Confirm("COPY " + in.shown + " to " + QuoteHost(out)) {
			continue
		}

		if opts.Test {
			r := CopyResult{Kind: CopyTested, Source: in.shown, Dest: out, DestHost: true}
			results = append(results, r)
			opts.Selection.Confirm.acted(r)

			continue
		}

		if err := s.checkHostAccess(out); err != nil {
			return results, err
		}

		attr := diskAttributes(in.attributes, in.records)

		var buf bytes.Buffer

		if noCarriageControl(attr) || attr.Format == ondisk.RecordFormatUndefined {
			for _, r := range in.records {
				buf.Write(r)
			}
		} else if err := writeRecordsFrom(&buf, &recordList{records: in.records}, attr, lfLineEnding); err != nil {
			return results, fmt.Errorf("copy: %w", err)
		}

		if err := s.writeHostFile(out, buf.Bytes()); err != nil {
			return results, fmt.Errorf("copy: %w", err)
		}

		// The tape's file is named in full, MUA0:[]NAME.TYPE;n, as COPY/LOG
		// names a tape file it copies to a disk (testdata/rms200).
		r := CopyResult{Kind: CopyCopied, Source: in.shown, Dest: out, DestHost: true}
		results = append(results, r)
		opts.Selection.Confirm.acted(r)
	}

	return results, nil
}

// TapeWriteError is a file COPY couldn't write to a tape: its name as
// the output, its input's, and why. Open says the create refused it,
// nothing written, and Spec is then the name as the create gave it
// (TapeName's OpenSpec).
type TapeWriteError struct {
	Spec, Source string
	Err          error
	Open         bool
}

func (e *TapeWriteError) Error() string {
	return fmt.Sprintf("error writing %s: %v", e.Spec, e.Err)
}

func (e *TapeWriteError) Unwrap() error { return e.Err }

// Status is the RMS status of the failure (tapeErrorStatus): for
// attributes the ACP refused, RMS$_CRE (VMS 7.1, testdata/rms200's
// C01).
func (e *TapeWriteError) Status() uint32 {
	if errors.Is(e.Err, ErrTapeBadAttributes) {
		return rmsCreateFailed
	}

	return tapeErrorStatus(e.Err)
}

// STV is the failure's secondary status, 0 for none: SS$_BADATTRIB
// under RMS$_CRE.
func (e *TapeWriteError) STV() uint32 {
	if errors.Is(e.Err, ErrTapeBadAttributes) {
		return ssBadAttrib
	}

	return 0
}

// tapeErrorStatus is the RMS status for err, a failure on a tape.
func tapeErrorStatus(err error) uint32 {
	switch {
	case err == nil:
		return 0
	case errors.Is(err, ErrTapeRecordSize):
		return rmsRecordSize
	case errors.Is(err, ErrTapeBadRecord):
		return rmsRecordError
	case errors.Is(err, ErrACPWriteLocked):
		return rmsWriteLocked
	case errors.Is(err, ErrACPNoSuchFile):
		return rmsFileNotFound
	}

	return rmsDeviceError
}

// ssBadAttrib is the ACP's refusal of attributes a tape's blocks can't
// hold.
var ssBadAttrib = vmsConst("SS$_BADATTRIB")
