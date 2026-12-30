package rms

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/tucats/govax/internal/hfs"
	"github.com/tucats/govax/internal/obj"
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/ods2/filespec"
	"github.com/tucats/ods2/ondisk"
	odsrms "github.com/tucats/ods2/rms"
	"github.com/tucats/ods2/volume"
)

// This file is docs/planning/PHASE-27 - MACRO32 objects.md subtask 9's record
// API: reading every record of a file, or creating a file from a list of
// records, wherever a FileLocation (location.go) says the file is. A command
// like MACRO reads its source and writes its object through it without caring
// which side each is on.
//
// A file on a volume has real record boundaries. A host file doesn't, so
// the caller says what kind of file it is, and that decides the host
// layout:
//
//   - TextRecords: lines of text. A host file is lines ending as the
//     host's do, LF (CR LF on Windows); reading one, a CR before an LF is
//     dropped. A new volume file is what VMS makes for
//     text: variable-length records with carriage-return carriage
//     control.
//   - VariableRecords: records whose boundaries are part of the data, such
//     as an object module's. A host file uses ODS-2's own on-disk layout
//     for variable-length records (obj.ReadRecords/obj.WriteRecords): a
//     2-byte length, the data, and a pad byte to an even length, the same
//     bytes a raw copy of the volume file's blocks has. A new volume file
//     has the attributes real VAX MACRO gives an object module.
//   - ImageBlocks: a VMS image, fixed-length 512-byte records. A host
//     file is the blocks one after another; a new volume file has real
//     LINK's attributes (RFM=FIX, 512-byte records).

// RecordKind is the kind of record file, which decides its host layout
// and its attributes on a volume.
type RecordKind int

const (
	// TextRecords is a text file.
	TextRecords RecordKind = iota

	// VariableRecords is a file of binary variable-length records.
	VariableRecords

	// ImageBlocks is a VMS image: fixed-length 512-byte records. A host
	// file is the blocks one after another, as a raw copy of the volume
	// file has them.
	ImageBlocks
)

// imageBlockSize is an image file's record (and block) size.
const imageBlockSize = 512

// recordKindAttributes gives each kind's attributes for a new volume
// file. The object module's are copied from real VAX MACRO's .OBJ files
// (testdata/disks/mar-exchange-vms.dsk): RFM=VAR, no carriage control, no
// maximum record size, and a default extension of 20 blocks. RecordSize
// is filled in with the longest record, as RMS does.
var recordKindAttributes = map[RecordKind]ondisk.RecAttr{
	TextRecords:     {Format: ondisk.RecordFormatVariable, Attributes: ratCarriageReturn},
	VariableRecords: {Format: ondisk.RecordFormatVariable, DefaultExtend: 20},
	// An image's attributes, as real LINK's are (mar-exchange2.dsk):
	// RFM=FIX, 512-byte records.
	ImageBlocks: {Format: ondisk.RecordFormatFixed, RecordSize: imageBlockSize, MaxRecordSize: imageBlockSize},
}

// hostLineEnd ends each line of a host text file as the host's own text
// files end them: CR LF on Windows, LF elsewhere. Reading a host text
// file drops a CR before an LF, so either reads back the same.
var hostLineEnd = func() string {
	if runtime.GOOS == "windows" {
		return "\r\n"
	}

	return "\n"
}()

// ratCarriageReturn is FAT$M_IMPLIEDCC (RAT=CR): each record is a line.
const ratCarriageReturn = 0x02

// hostRecordTypes names the file types whose host files COPY keeps in a
// record kind's host layout, so that records survive a copy in either
// direction. A type not listed here is copied as text, or as raw blocks
// with /BINARY.
var hostRecordTypes = map[string]RecordKind{
	"OBJ": VariableRecords,
}

// ReadRecordFile reads every record of the file at loc, and returns them
// with the location of the file actually read: for a volume, its full
// specification with its version. A volume specification must name one
// file; with no version, it's the highest.
//
// While it reads, it is one of the file's openers, sharing it with other
// readers alone (readhold.go): a file another opener keeps readers out of,
// or has open to write, is a *LockedError.
func (s *Session) ReadRecordFile(loc FileLocation, kind RecordKind) ([][]byte, FileLocation, error) {
	return s.readRecords(loc, kind, false, ShareReaders)
}

// ReadRecordFileWith is ReadRecordFile with the reader's sharing given:
// TYPE's, ShareAll, reads a file a writer that shares it has open.
func (s *Session) ReadRecordFileWith(loc FileLocation, kind RecordKind, share ReaderSharing) ([][]byte, FileLocation, error) {
	return s.readRecords(loc, kind, false, share)
}

// ReadProcedure is ReadRecordFile for DCL's @, of a command procedure,
// which the file must give R or E: VMS 7.1's @ opened a procedure giving
// either alone, and refused one giving neither (the probe's A.4, answer
// 4). Whether DCL runs the lines of one giving E alone is open (A.4's
// "Open for a later round"); govax runs them.
func (s *Session) ReadProcedure(loc FileLocation) ([][]byte, FileLocation, error) {
	return s.readRecords(loc, TextRecords, true, ShareReaders)
}

// readRecords is ReadRecordFile, the file needing R, or with run R or E,
// read with sharing share.
func (s *Session) readRecords(loc FileLocation, kind RecordKind, run bool, share ReaderSharing) ([][]byte, FileLocation, error) {
	if loc.Host {
		records, err := s.readHostRecords(loc.Name, kind, share)

		return records, loc, err
	}

	var (
		records [][]byte
		found   FileLocation
	)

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

		// The file must give R (or, for @, R or E); then the read is the
		// reader's hold's (readhold.go).
		_, err = s.openChecked(vol, m, security.Read, r.shownFile(m))
		if _, denied := IsDenied(err); denied && run {
			_, err = s.openChecked(vol, m, security.Execute, r.shownFile(m))
		}

		if err != nil {
			return err
		}

		found = FileLocation{Name: r.shownFile(m)}

		hold, err := s.holdToRead(r.Spec.Device, m, share.shr(), found.Name)
		if err != nil {
			return err
		}

		defer releaseRead(hold)

		records, err = readVolumeRecords(hold.file, kind, s.blocks())

		return err
	})
	if err != nil {
		return nil, lockedAt(err, found), fmt.Errorf("rms: reading %s: %w", loc.Name, err)
	}

	return records, found, nil
}

// lockedAt is found, the file a read found, when err is a *LockedError
// (so that a caller may wait for the file, or name it); none otherwise.
func lockedAt(err error, found FileLocation) FileLocation {
	var locked *LockedError
	if errors.As(err, &locked) {
		return found
	}

	return FileLocation{}
}

// ReadRawFile reads the bytes of the file at loc, whatever its records: a
// host file whole, or a volume file's blocks up to its end-of-file byte,
// as COPY/BINARY copies it. LINK reads libraries and shareable images this
// way. It returns the location of the file actually read, as
// ReadRecordFile does, and is an opener while it reads, as ReadRecordFile
// is: a *LockedError comes with the location of the file found.
func (s *Session) ReadRawFile(loc FileLocation) ([]byte, FileLocation, error) {
	return s.readRaw(loc, nil, 0)
}

// ReadRawFileUpTo is ReadRawFile for a file that may hold limit bytes at
// most. A longer file is not read: the error is a *TooLargeError, which
// comes after the access checks, so it tells nothing of a file that the
// process may not read. It is for a file whose content govax keeps in
// its own memory on a user's word, a message file (dclcmd's SET MESSAGE,
// machine's readMessagePointer).
func (s *Session) ReadRawFileUpTo(loc FileLocation, limit int64) ([]byte, FileLocation, error) {
	return s.readRaw(loc, nil, limit)
}

// TooLargeError is ReadRawFileUpTo's refusal of a file longer than its
// limit.
type TooLargeError struct {
	Spec        string
	Size, Limit int64
}

func (e *TooLargeError) Error() string {
	return fmt.Sprintf("%s is %d bytes, more than the %d allowed", e.Spec, e.Size, e.Limit)
}

// ReadImageFile is ReadRawFile for the image activator with paging off:
// the image's directories must let the process look it up, and the file
// give it R or E (imageAllowed), as AccessImage checks with paging on.
func (s *Session) ReadImageFile(loc FileLocation) ([]byte, FileLocation, error) {
	return s.readRaw(loc, s.imageAllowed, 0)
}

// readRaw is ReadRawFile, with allowed, if not nil, asked of the volume
// file found before it's read. limit, if not 0, is the most bytes that
// the file may hold (ReadRawFileUpTo).
func (s *Session) readRaw(loc FileLocation, allowed func(*volume.Volume, filespec.Match, *ondisk.FileHeader) error, limit int64) ([]byte, FileLocation, error) {
	if loc.Host {
		data, err := s.readHostLimited(loc.Name, ShareReaders, limit)

		return data, loc, err
	}

	var (
		buf   bytes.Buffer
		found FileLocation
	)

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

		// An image needs R or E (allowed), anything else R; then the read
		// is the reader's hold's (readhold.go).
		if allowed != nil {
			f, err := vol.OpenFID(matches[0].Fid)
			if err != nil {
				return err
			}

			if err := allowed(vol, matches[0], &f.Header); err != nil {
				return err
			}
		} else if _, err := s.openChecked(vol, matches[0], security.Read, r.shownFile(matches[0])); err != nil {
			return err
		}

		found = FileLocation{Name: r.shownFile(matches[0]), Physical: r.name.physicalFile(matches[0].Dirs, matches[0].ShortName(';'))}

		hold, err := s.holdToRead(r.Spec.Device, matches[0], shrGet, found.Name)
		if err != nil {
			return err
		}

		defer releaseRead(hold)

		if size := rawByteLength(hold.file); limit > 0 && size > limit {
			return &TooLargeError{Spec: found.Name, Size: size, Limit: limit}
		}

		return copyRawTo(&buf, hold.file)
	})
	if err != nil {
		return nil, lockedAt(err, found), fmt.Errorf("rms: reading %s: %w", loc.Name, err)
	}

	return buf.Bytes(), found, nil
}

// RevisionDate returns when the file at loc was last revised: a volume
// file's revision date from its header, or a host file's modification
// time. MACRO's listing shows it for the source file. A host file that
// can't be found (one read through the host fallback, say) has none, and
// gives the zero time.
func (s *Session) RevisionDate(loc FileLocation) (time.Time, error) {
	if loc.Host {
		info, err := os.Stat(loc.Name)
		if err != nil {
			return time.Time{}, nil //nolint:nilerr // no date is no error
		}

		return info.ModTime(), nil
	}

	var revised time.Time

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

		f, err := vol.OpenFID(matches[0].Fid)
		if err != nil {
			return err
		}

		ident, err := f.Header.Ident()
		if err != nil {
			return err
		}

		revised = ident.RevisionDate.Time()

		return nil
	})
	if err != nil {
		return time.Time{}, fmt.Errorf("rms: reading %s: %w", loc.Name, err)
	}

	return revised, nil
}

// SourceAttributes are the facts a debugger's source correlation records
// keep of a source file, so that the debugger can tell it has the file
// that was compiled: its creation date, the block holding its end of
// file and the first free byte in that block, and its record format and
// organization (the file header's FAT$B_RTYPE).
type SourceAttributes struct {
	Created   time.Time
	EOFBlock  uint32
	FirstFree uint16
	Format    byte
}

// streamLFSequential is a sequential file of stream-LF records, as a host
// file is described.
const streamLFSequential = byte(ondisk.RecordFormatStreamLF)

// SourceAttributesOf returns the source attributes of the file at loc. A
// host file is described as a stream-LF file of its size, created when it
// was last modified.
func (s *Session) SourceAttributesOf(loc FileLocation) (SourceAttributes, error) {
	if loc.Host {
		info, err := os.Stat(loc.Name)
		if err != nil {
			return SourceAttributes{}, fmt.Errorf("rms: reading %s: %w", loc.Name, err)
		}

		size := info.Size()

		return SourceAttributes{
			Created:   info.ModTime(),
			EOFBlock:  uint32(size/ondisk.BlockSize) + 1,
			FirstFree: uint16(size % ondisk.BlockSize),
			Format:    streamLFSequential,
		}, nil
	}

	var attrs SourceAttributes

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

		f, err := vol.OpenFID(matches[0].Fid)
		if err != nil {
			return err
		}

		ident, err := f.Header.Ident()
		if err != nil {
			return err
		}

		ra := f.Header.RecordAttributes
		attrs = SourceAttributes{
			Created:   ident.CreationDate.Time(),
			EOFBlock:  ra.EndOfFileBlock,
			FirstFree: ra.FirstFreeByte,
			Format:    byte(ra.Format),
		}

		return nil
	})
	if err != nil {
		return SourceAttributes{}, fmt.Errorf("rms: reading %s: %w", loc.Name, err)
	}

	return attrs, nil
}

// readHostRecords reads a host file (hostfile.go) in kind's layout, with
// sharing share.
func (s *Session) readHostRecords(path string, kind RecordKind, share ReaderSharing) ([][]byte, error) {
	data, err := s.readHostFile(path, share)
	if err != nil {
		return nil, err
	}

	return hostRecords(path, data, kind)
}

// hostRecords splits a host file's bytes, read from path, into records in
// kind's layout.
func hostRecords(path string, data []byte, kind RecordKind) ([][]byte, error) {
	switch kind {
	case VariableRecords:
		records, err := obj.ReadRecords(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("%s: not a variable-length record file: %w", path, err)
		}

		return records, nil

	case ImageBlocks:
		if len(data)%imageBlockSize != 0 {
			return nil, fmt.Errorf("%s: %d bytes isn't a whole number of blocks", path, len(data))
		}

		var records [][]byte
		for i := 0; i < len(data); i += imageBlockSize {
			records = append(records, data[i:i+imageBlockSize])
		}

		return records, nil
	}

	return splitLines(data), nil
}

// splitLines splits text into lines, dropping each line's LF and a CR
// before it. A last line with no LF is still a line.
func splitLines(data []byte) [][]byte {
	var out [][]byte

	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(nil, len(data)+1)

	for sc.Scan() {
		out = append(out, bytes.Clone(sc.Bytes()))
	}

	return out
}

// readVolumeRecords reads every record of a volume file. A VFC file's
// fixed control bytes aren't part of a text line, so they're dropped.
// Variable records in a file with no record structure (one copied in
// with an older COPY/BINARY, as raw blocks) are read from its bytes in
// the host layout, which is the same as the on-disk one.
//
// y, if not nil, counts the records read (yield.go).
func readVolumeRecords(f *volume.File, kind RecordKind, y *blockYields) ([][]byte, error) {
	attr := f.Header.RecordAttributes

	if kind == VariableRecords && attr.Format == ondisk.RecordFormatUndefined {
		var buf bytes.Buffer
		if err := copyRawTo(&buf, f); err != nil {
			return nil, err
		}

		return obj.ReadRecords(&buf)
	}

	r, err := odsrms.NewReader(f)
	if err != nil {
		return nil, err
	}

	var out [][]byte

	for {
		rec, err := r.Next()
		if errors.Is(err, io.EOF) {
			return out, nil
		}

		if err != nil {
			return nil, err
		}

		if kind == TextRecords && attr.Format == ondisk.RecordFormatVFC && len(rec) >= int(attr.VfcSize) {
			rec = rec[attr.VfcSize:]
		}

		out = append(out, rec)
		y.tick()
	}
}

// CreateRecordFile creates a file at loc holding records, as kind's
// layout and attributes say, and returns its location: for a volume, its
// full specification with the version it got (the next one, unless loc
// names a version). A host file is written in full to a temporary file
// first and then renamed, so a failure never leaves a partial file or
// replaces a good one.
func (s *Session) CreateRecordFile(loc FileLocation, kind RecordKind, records [][]byte) (FileLocation, error) {
	return s.CreateRecordFileAs(loc, kind, records, ExplicitProfile{})
}

// CreateRecordFileAs is CreateRecordFile with explicit, what the creator
// asks for of a volume file's profile (CREATE's /OWNER_UIC and
// /PROTECTION): an owner the process may not give is a *DeniedError, and
// nothing is made. A host file has no profile.
func (s *Session) CreateRecordFileAs(loc FileLocation, kind RecordKind, records [][]byte, explicit ExplicitProfile) (FileLocation, error) {
	if loc.Host {
		return loc, s.writeHostRecords(loc.Name, kind, records)
	}

	if loc.Printer {
		return loc, s.printRecords(loc, records)
	}

	created, err := s.createVolumeRecordsAllocated(loc.Name, newRecordAttributes(kind, records), records, 0, explicit)
	if err != nil {
		return FileLocation{}, fmt.Errorf("rms: creating %s: %w", loc.Name, err)
	}

	return created, nil
}

// CreateVFCFile creates a text file of VFC records at loc, each record's
// first control bytes its fixed control (FAB$B_FSZ), with carriage-return
// carriage control, as EDIT/SUM/HEADER makes its output: the longest record
// the file records counts its data alone, and it has no maximum (the phase
// doc's U11). A host file has no fixed control: it is the records' data as
// lines of text.
func (s *Session) CreateVFCFile(loc FileLocation, control int, records [][]byte) (FileLocation, error) {
	if loc.Host {
		data := make([][]byte, len(records))
		for i, r := range records {
			data[i] = r[min(control, len(r)):]
		}

		return loc, s.writeHostRecords(loc.Name, TextRecords, data)
	}

	// A printer takes the records' data too, without the fixed control.
	if loc.Printer {
		data := make([][]byte, len(records))
		for i, r := range records {
			data[i] = r[min(control, len(r)):]
		}

		return loc, s.printRecords(loc, data)
	}

	attr := ondisk.RecAttr{Format: ondisk.RecordFormatVFC, Attributes: ratCarriageReturn, VfcSize: uint8(control)}

	for _, r := range records {
		if n := len(r) - control; n > int(attr.RecordSize) {
			attr.RecordSize = uint16(min(n, 0xFFFF))
		}
	}

	created, err := s.createVolumeRecordsAllocated(loc.Name, attr, records, 0, ExplicitProfile{})
	if err != nil {
		return FileLocation{}, fmt.Errorf("rms: creating %s: %w", loc.Name, err)
	}

	return created, nil
}

// CreateAllowed reports whether the session's process may make the file
// at loc, as CreateRecordFile would check it when it made it, for a
// utility that asks before it reads what the file is to hold (CREATE,
// from SYS$INPUT): a *DeniedError if not. A host file, a name that
// doesn't resolve, and a directory that isn't there are CreateRecordFile's
// to report.
func (s *Session) CreateAllowed(loc FileLocation) error {
	return s.CreateAllowedAs(loc, ExplicitProfile{})
}

// CreateAllowedAs is CreateAllowed for a creator asking for explicit: an
// owner the process may not give the file is refused too, as VMS 7.1's
// CREATE/OWNER_UIC of another's UIC was (A.4, round 2:
// %CREATE-E-OPENOUT over RMS$_PRV, before any input was read).
func (s *Session) CreateAllowedAs(loc FileLocation, explicit ExplicitProfile) error {
	if loc.Host {
		return nil
	}

	vol, spec, err := s.resolveVolume(loc.Name)
	if err != nil {
		return nil //nolint:nilerr // CreateRecordFile reports it
	}

	creds := s.Identity()

	if err := pathAllowed(creds, vol, spec.Dirs); err != nil {
		return outputDenied(err, spec, "")
	}

	dir, err := filespec.ResolveDirectory(vol, spec.Dirs)
	if err != nil {
		return nil //nolint:nilerr // CreateRecordFile reports it
	}

	version, _ := parseOpenVersion(spec.Version)
	name := spec.Name + "." + spec.Type
	who := s.creator(explicit)

	if err := createAllowed(who, vol, dir, name, version); err != nil {
		return outputDenied(err, spec, "")
	}

	if _, err := newFileProfile(who, vol, dir, name); errors.Is(err, ErrNoPrivilege) {
		return outputDenied(&DeniedError{Output: true}, spec, "")
	}

	return nil
}

// OutputPossible reports whether the file at loc could be made now, for
// a utility that opens its output before it does its work, as VMS's
// ANALYZE does (testdata/msg157's O12): the error CreateRecordFile would
// return for a device that isn't there or can't be written, a directory
// that isn't there, or a process the protection refuses, and nil
// otherwise. Nothing is made. A host file's directory that isn't there
// is RMS$_DNF; anything else about a host file is CreateRecordFile's to
// report.
func (s *Session) OutputPossible(loc FileLocation) error {
	if loc.Host {
		if _, err := s.hostContext().Stat(filepath.Dir(loc.Name)); err != nil && hfs.Status(err) == hfs.StatusFNF {
			return &hfs.Error{Op: "create", Path: loc.Name, Status: hfs.StatusDNF}
		}

		return nil
	}

	// A printer takes any file of records (printerloc.go).
	if loc.Printer {
		return nil
	}

	vol, spec, err := s.resolveVolume(loc.Name)
	if err != nil {
		return fmt.Errorf("rms: creating %s: %w", loc.Name, err)
	}

	if !s.Mounts.Writable(spec.Device) {
		return fmt.Errorf("rms: creating %s: %s: %w", loc.Name, spec.Device, ErrACPWriteLocked)
	}

	if err := pathAllowed(s.Identity(), vol, spec.Dirs); err != nil {
		return outputDenied(err, spec, "")
	}

	if _, err := filespec.ResolveDirectory(vol, spec.Dirs); err != nil {
		return fmt.Errorf("rms: creating %s: %w", loc.Name, err)
	}

	return s.CreateAllowed(loc)
}

// rewriteTempName is the file RewriteRecordFile keeps its safe copy in,
// beside the file it rewrites.
const rewriteTempName, rewriteTempType = "GOVAX$REWRITE", "TMP"

// RewriteRecordFile replaces the contents of the existing file at loc with
// records, keeping its name and version, as a program that updates a file
// in place leaves it (VMS's LIBRARIAN updating a library). A host file is
// replaced as CreateRecordFile replaces one. A volume file's location
// must name its version (as ReadRecordFile's result does).
//
// ods2 can't rewrite a file's blocks in place to a new length, so a volume
// file is replaced in four steps, each leaving a complete copy of either
// the old or the new contents: the records are written to a temporary
// file (GOVAX$REWRITE.TMP) beside it; the old version is deleted; the
// records are written again at the old version; and the temporary file is
// deleted. A failure writing the temporary file changes nothing. If the
// file can't be written again after the old version is deleted, the error
// names the temporary file, which holds the new contents. Going through a
// different name keeps the file's version limit from purging the new
// version: its count of versions is the same afterwards as before. The
// file keeps its version limit too. It gets a new file ID and creation
// date, where an update in place would keep them.
//
// The four steps are one: the session's loops give the machine up at none
// of them (yield.go), so another process never finds the file missing, or
// half written, or reads the temporary file's version of it
// (docs/planning/PHASE-155 - library updates.md).
func (s *Session) RewriteRecordFile(loc FileLocation, kind RecordKind, records [][]byte) (FileLocation, error) {
	if loc.Host {
		return loc, s.writeHostRecords(loc.Name, kind, records)
	}

	defer s.Yielding(nil)()

	failed := func(err error) (FileLocation, error) {
		return FileLocation{}, fmt.Errorf("rms: rewriting %s: %w", loc.Name, err)
	}

	_, spec, err := s.resolveVolume(loc.Name)
	if err != nil {
		return failed(err)
	}

	version, ok := parseOpenVersion(spec.Version)
	if !ok || version == 0 {
		return failed(fmt.Errorf("the file's version must be given"))
	}

	// Rewriting is writing the file: it must give R and W (the directory's
	// R and W, for the new file in place of it, are createVolumeRecords').
	if err := s.firstSpec(spec.String(), func(vol *volume.Volume, r resolvedSpec) error {
		matches, err := s.openMatches(vol, r.Spec, loc.Name)
		if err != nil || len(matches) != 1 {
			return err
		}

		_, err = s.openChecked(vol, matches[0], security.Read|security.Write, r.shownFile(matches[0]))

		return err
	}); err != nil {
		if _, denied := IsDenied(err); denied {
			return failed(err)
		}
	}

	// The file's version limit, which the new file would otherwise take
	// from its directory, there being no other version of it.
	limit, err := s.versionLimit(spec.String(), 0, false)
	if err != nil {
		return failed(err)
	}

	// The file keeps its allocation, as a file updated in place does.
	alloc, err := s.allocatedBlocks(spec.String())
	if err != nil {
		return failed(err)
	}

	temp := spec
	temp.Name, temp.Type, temp.Version = rewriteTempName, rewriteTempType, ""

	tempLoc, err := s.createVolumeRecords(temp.String(), kind, records)
	if err != nil {
		return failed(err)
	}

	if err := s.deleteVersion(spec.String()); err != nil {
		_ = s.deleteVersion(tempLoc.Name)

		return failed(err)
	}

	created, err := s.createVolumeRecordsAllocated(spec.String(), newRecordAttributes(kind, records), records, alloc, ExplicitProfile{})
	if err != nil {
		return failed(fmt.Errorf("%w (the new contents are in %s)", err, tempLoc.Name))
	}

	if _, err := s.versionLimit(created.Name, limit, true); err != nil {
		return created, fmt.Errorf("rms: rewriting %s: %w", loc.Name, err)
	}

	if err := s.deleteVersion(tempLoc.Name); err != nil {
		return created, fmt.Errorf("rms: rewriting %s: removing %s: %w", loc.Name, tempLoc.Name, err)
	}

	return created, nil
}

// versionLimit returns the version limit of the volume file named by its
// full specification, and with set, first sets it to limit.
func (s *Session) versionLimit(text string, limit uint16, set bool) (uint16, error) {
	vol, spec, err := s.resolveVolume(text)
	if err != nil {
		return 0, err
	}

	version, _ := parseOpenVersion(spec.Version)

	dir, _, _, err := resolveVolumeDest(s.Identity(), vol, spec)
	if err != nil {
		return 0, err
	}

	entry, err := dir.Lookup(spec.Name+"."+spec.Type, version)
	if err != nil {
		return 0, err
	}

	f, err := vol.OpenFID(entry.Fid)
	if err != nil {
		return 0, err
	}

	if set && f.Header.RecordAttributes.VersionLimit != limit {
		if err := volume.SetVersionLimit(f, limit); err != nil {
			return 0, err
		}
	}

	return f.Header.RecordAttributes.VersionLimit, nil
}

// DeleteVersion deletes one version of a volume file, named by its full
// specification: a utility's output it couldn't finish.
func (s *Session) DeleteVersion(text string) error { return s.deleteVersion(text) }

// deleteVersion deletes one version of a volume file, named by its full
// specification.
func (s *Session) deleteVersion(text string) error {
	vol, spec, err := s.resolveVolume(text)
	if err != nil {
		return err
	}

	version, ok := parseOpenVersion(spec.Version)
	if !ok || version == 0 {
		return fmt.Errorf("%s: no version to delete", text)
	}

	dir, bm, ib, err := resolveVolumeDest(s.Identity(), vol, spec)
	if err != nil {
		return err
	}

	return volume.DeleteFile(dir, spec.Name+"."+spec.Type, version, bm, ib)
}

// writeHostRecords writes a host file in kind's layout (writeHostFile).
func (s *Session) writeHostRecords(path string, kind RecordKind, records [][]byte) error {
	var buf bytes.Buffer

	switch kind {
	case VariableRecords:
		if err := obj.WriteRecords(&buf, records); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}

	case ImageBlocks:
		for _, rec := range records {
			if len(rec) != imageBlockSize {
				return fmt.Errorf("%s: a %d-byte record in an image", path, len(rec))
			}

			buf.Write(rec)
		}

	default:
		for _, rec := range records {
			buf.Write(rec)
			buf.WriteString(hostLineEnd)
		}
	}

	return s.writeHostFile(path, buf.Bytes())
}

// createVolumeRecords creates a volume file holding records.
func (s *Session) createVolumeRecords(text string, kind RecordKind, records [][]byte) (FileLocation, error) {
	return s.createVolumeRecordsAllocated(text, newRecordAttributes(kind, records), records, 0, ExplicitProfile{})
}

// CreateRecordFileAllocated is CreateRecordFile with at least alloc blocks
// allocated to a volume file, as an RMS $CREATE with FAB$L_ALQ allocates
// them (LIBRARY/CREATE's /CREATE=BLOCKS, LBR$OPEN's CRE$L_ALLOC). The volume
// rounds the allocation up to its cluster. A host file takes no allocation,
// and neither does a volume file when the volume hasn't room for it.
func (s *Session) CreateRecordFileAllocated(loc FileLocation, kind RecordKind, records [][]byte, alloc uint32) (FileLocation, error) {
	if loc.Host {
		return loc, s.writeHostRecords(loc.Name, kind, records)
	}

	if loc.Printer {
		return loc, s.printRecords(loc, records)
	}

	created, err := s.createVolumeRecordsAllocated(loc.Name, newRecordAttributes(kind, records), records, alloc, ExplicitProfile{})
	if err != nil {
		return FileLocation{}, fmt.Errorf("rms: creating %s: %w", loc.Name, err)
	}

	return created, nil
}

// AllocatedBlocks is how many blocks are allocated to the file at loc: 0
// for a host file.
func (s *Session) AllocatedBlocks(loc FileLocation) (uint32, error) {
	if loc.Host {
		return 0, nil
	}

	return s.allocatedBlocks(loc.Name)
}

// allocatedBlocks is how many blocks are allocated to the volume file named
// by its full specification.
func (s *Session) allocatedBlocks(text string) (uint32, error) {
	var blocks uint32

	err := s.firstSpec(text, func(vol *volume.Volume, r resolvedSpec) error {
		matches, err := s.openMatches(vol, r.Spec, text)
		if err != nil {
			return err
		}

		if len(matches) != 1 {
			return &NotFoundError{Spec: text}
		}

		f, err := vol.OpenFID(matches[0].Fid)
		if err != nil {
			return err
		}

		blocks = f.Blocks()

		return nil
	})

	return blocks, err
}

// createVolumeRecordsAllocated creates a volume file holding records, with
// at least alloc blocks, its profile by VMS's rules and explicit
// (profile.go).
//
// The file is its creator's while it is written (newfile.go): a process
// that opens it meanwhile finds it locked.
func (s *Session) createVolumeRecordsAllocated(text string, attr ondisk.RecAttr, records [][]byte, alloc uint32, explicit ExplicitProfile) (FileLocation, error) {
	return s.createVolumeRecordsWith(text, attr, records, alloc, explicit, 0)
}

// createVolumeRecordsWith is createVolumeRecordsAllocated with fch, file
// characteristics (FCH$ bits) the new file's header is given beside
// those the volume gives it: a copy from a tape (tapecopy.go) takes the
// erase characteristic so.
func (s *Session) createVolumeRecordsWith(text string, attr ondisk.RecAttr, records [][]byte, alloc uint32, explicit ExplicitProfile, fch uint32) (_ FileLocation, err error) {
	vol, spec, err := s.resolveVolume(text)
	if err != nil {
		return FileLocation{}, err
	}

	// A name may be empty when the type isn't: VMS 7.3's @/OUTPUT=.LOG
	// made a file named .LOG;1 (testdata/dcl50's round 1).
	if spec.Name+spec.Type == "" || strings.ContainsAny(spec.Name+spec.Type+spec.Version, "*%") {
		return FileLocation{}, &NameError{Spec: text, Status: rmsWildcardError}
	}

	if !s.Mounts.Writable(spec.Device) {
		return FileLocation{}, fmt.Errorf("%s: %w", spec.Device, ErrACPWriteLocked)
	}

	var version uint16

	if spec.Version != "" {
		v, ok := parseOpenVersion(spec.Version)
		if !ok || v > 32767 {
			return FileLocation{}, fmt.Errorf("version %q: a new file needs a version from 1 to 32767", spec.Version)
		}

		version = v
	}

	dir, bm, ib, err := resolveVolumeDest(s.Identity(), vol, spec)
	if err != nil {
		return FileLocation{}, outputDenied(err, spec, "")
	}

	fullName := spec.Name + "." + spec.Type

	who := s.creator(explicit)

	if err := createAllowed(who, vol, dir, fullName, version); err != nil {
		return FileLocation{}, outputDenied(err, spec, "")
	}

	profile, err := newFileProfile(who, vol, dir, fullName)
	if errors.Is(err, ErrNoPrivilege) {
		return FileLocation{}, outputDenied(&DeniedError{Output: true}, spec, "")
	}

	if err != nil {
		return FileLocation{}, err
	}

	f, err := vol.CreateFileVersionWith(dir, fullName, version, attr, profile, bm, ib)
	if err == nil {
		err = retainNewFile(vol, f)
	}

	if err == nil && fch != 0 {
		err = volume.UpdateHeader(f, func(h *ondisk.FileHeader, _ *ondisk.Ident) {
			h.FileCharacteristics |= fch
		})
	}

	if err != nil {
		return FileLocation{}, err
	}

	hold, err := s.Mounts.holdNewFile(vol, f, s.PID)
	if err != nil {
		return FileLocation{}, err
	}

	defer releaseNewFile(hold, &err)

	// Writing the records gives the machine up now and then (yield.go),
	// and the directory is opened again after.
	y := s.blocks()

	// The file is given the blocks its records need, or the allocation
	// asked for if that is more, in one extension before they are
	// written: extended a block at a time as each block is written, every
	// block would cost a bitmap block and the file header written too
	// (docs/PERFORMANCE.md, "Check: the system volume's refresh at every
	// start", R5). It is done only where the blocks are those the block at
	// a time extension would have taken (inPlaceExtension), so a file's
	// place on the volume is what it was. An extension the volume or the
	// owner's disk quota hasn't room for is left out, and the records are
	// written as before, the file extended block by block until the
	// volume fills.
	reserved := max(recordBlocks(records), alloc)
	if reserved > 0 && inPlaceExtension(f, bm, reserved) {
		_ = volume.Extend(f, bm, ib, reserved)
	}

	// A volume that fills as the records are written leaves the file made,
	// as VMS 7.1's CREATE left it (testdata/err113's FULL): a
	// *DeviceFullError naming it with its version.
	err = putRecords(f, records, y)

	// What the records didn't use of the extension goes back, so the file
	// keeps the blocks they take (and the allocation asked for), as it
	// would have extended a block at a time.
	if keep := max(f.UsedBlocks(), alloc); f.Blocks() > keep {
		if terr := volume.Truncate(f, bm, keep); terr != nil && err == nil {
			err = terr
		}
	}

	if y.gaveUp() {
		if rerr := reopenDirectory(vol, &dir); rerr != nil && err == nil {
			err = rerr
		}
	}

	if err != nil {
		if DeviceFull(err) {
			made := version
			if made == 0 {
				made, _ = lookUpVersion(dir, fullName)
			}

			full := spec
			full.Version = fmt.Sprint(made)

			return FileLocation{}, &DeviceFullError{Spec: full.String(), Err: err}
		}

		return FileLocation{}, err
	}

	// An allocation the volume hasn't room for is left out, and the file
	// keeps the blocks its records take: VMS's $CREATE would fail with
	// RMS$_FUL, but a library's 100 blocks shouldn't fill a small volume
	// that holds its records.
	if alloc > f.Blocks() {
		_ = volume.Extend(f, bm, ib, alloc-f.Blocks())
	}

	if version == 0 {
		if version, err = lookUpVersion(dir, fullName); err != nil {
			return FileLocation{}, err
		}
	}

	spec.Version = fmt.Sprint(version)

	return FileLocation{Name: spec.String()}, nil
}

// newRecordAttributes is kind's attributes for a new file holding
// records, with RecordSize the longest record (a fixed-length record
// file's is its record size).
func newRecordAttributes(kind RecordKind, records [][]byte) ondisk.RecAttr {
	attr := recordKindAttributes[kind]
	if attr.Format == ondisk.RecordFormatFixed {
		return attr
	}

	for _, rec := range records {
		if len(rec) > int(attr.RecordSize) {
			attr.RecordSize = uint16(min(len(rec), 0xFFFF))
		}
	}

	return attr
}

// inPlaceExtension reports whether extending the new, empty file f by
// blocks in one extension takes the blocks a block at a time extension
// would: the first free clusters on the volume, one run long enough for
// them all. Extended a block at a time, a file takes the first free
// cluster each time, so on a fragmented volume it fills the holes in
// order; one extension takes the largest free runs first. The two agree
// only when the first free run holds the whole extension. ANALYZE's
// damage sample (internal/anldisk/damage) builds a file in holes this
// way, whose layout VMS's analysis of it was probed against.
func inPlaceExtension(f *volume.File, bm *volume.Bitmap, blocks uint32) bool {
	cluster := max(uint32(f.Device.Home.ClusterSize), 1)

	first, err := bm.FindFree(1)
	if err != nil {
		return false
	}

	run, err := bm.FindFree((blocks + cluster - 1) / cluster)

	return err == nil && run.StartLBN == first.StartLBN
}

// recordBlocks estimates the blocks records take in a sequential file,
// for the one extension a new file is given before they are written:
// each record's bytes with four more, room for a variable-length record's
// count word, a VFC header, and the pad byte that keeps the next record
// on a word boundary. A fixed-length file's 512-byte records come out a
// little over, which the truncate after the writing gives back; an
// estimate short of the records only means the last blocks are extended
// one at a time, as they were before.
func recordBlocks(records [][]byte) uint32 {
	var bytes uint64

	for _, r := range records {
		bytes += uint64(len(r)) + 4
	}

	blocks := (bytes + ondisk.BlockSize - 1) / ondisk.BlockSize

	return uint32(min(blocks, math.MaxUint32))
}

// putRecords writes records to a file just created, and closes it.
func putRecords(f *volume.File, records [][]byte, y *blockYields) error {
	// Undefined records are the file's bytes one after another, which
	// are written as they are: ods2's writer takes each to be the
	// file's largest record long, but a tape's undefined records are
	// its blocks, longer than that (VMS 7.1's copy of U.BIN from a tape
	// was one record of 2048 bytes, the file's largest 512,
	// testdata/rms200's C03).
	if f.Header.RecordAttributes.Format == ondisk.RecordFormatUndefined {
		data := bytes.Join(records, nil)
		y.tick()

		return copyHostRawToVolume(f, bytes.NewReader(data), int64(len(data)))
	}

	w, err := odsrms.NewWriter(f)
	if err != nil {
		return err
	}

	for _, rec := range records {
		if err := w.Put(rec); err != nil {
			return err
		}

		y.tick()
	}

	return w.Close()
}
