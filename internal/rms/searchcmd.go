package rms

import (
	"bytes"
	"errors"
	"io"
	"strings"

	"github.com/tucats/govax/internal/security"
	"github.com/tucats/ods2/filespec"
	"github.com/tucats/ods2/ondisk"
	odsrms "github.com/tucats/ods2/rms"
	"github.com/tucats/ods2/volume"
)

// SEARCH's files (docs/planning/PHASE-139 - file selection qualifiers.md,
// subtask 10): DCL's SEARCH reads each file a specification finds and the
// file selection qualifiers take, record by record, and shows the
// records that hold its strings (internal/dclcmd/search.go). This is the
// finding and the reading; the matching is the command's.

// SearchedFile is one file SEARCH reads: its full name, as SEARCH's
// heading and messages show it, and its records' text.
type SearchedFile struct {
	Name    string
	Records [][]byte

	// Host is the host file's path for a host file, whose Name is the
	// path in quotes as messages show it; "" for a file on a volume or
	// a tape.
	Host string

	// Format and Attributes are the file's record format and record
	// attributes (FAB$B_RFM, FAB$B_RAT), which APPEND compares with its
	// output's.
	Format, Attributes uint8
}

// CopySource is f as a copy's input: its host path and true for a host
// file, else its name and false. A host file's Name is quoted for the
// messages, and would be taken as a VMS name.
func (f SearchedFile) CopySource() (string, bool) {
	if f.Host != "" {
		return f.Host, true
	}

	return f.Name, false
}

// SearchFiles calls visit with each file specText finds that sel takes,
// in the search's order: a wildcard's every file, a search list's first
// element that finds one, as TYPE's (User's Manual §11.7). /CONFIRM asks
// "Search file DUA1:[W]A.TXT;1 ? [N]: " of each before it is read, as VMS
// 7.1's SEARCH asked (testdata/sel139's K16). A directory file isn't
// searched. None found is a *NotFoundError, files found and every one
// left out one marked LeftOut.
func (s *Session) SearchFiles(specText string, sel FileSelection, visit func(SearchedFile) error) error {
	return s.ReadSelectedFiles(specText, sel, func(name string) string { return "Search file " + name }, visit)
}

// ReadSelectedFiles is SearchFiles with question making /CONFIRM's
// question about each file from its name: APPEND's names the output too.
func (s *Session) ReadSelectedFiles(specText string, sel FileSelection, question func(name string) string, visit func(SearchedFile) error) error {
	if loc, ok := s.selectedHostFile(specText); ok {
		return s.readSelectedHostFile(loc, specText, sel, question, visit)
	}

	if n, ok := s.TapeNameOf(specText); ok {
		return s.readSelectedTapeFiles(n, sel, question, visit)
	}

	return s.firstSpec(specText, func(vol *volume.Volume, r resolvedSpec) error {
		matches, err := s.globChecked(vol, r.Spec)
		if err != nil {
			return err
		}

		if matches, err = selectFound(vol, matches, sel, specText); err != nil {
			return err
		}

		for i, m := range matches {
			if sel.Confirm.Quit() {
				return nil
			}

			if strings.EqualFold(m.Type, "DIR") {
				continue
			}

			// Between two files the machine may be given up (yield.go).
			if i > 0 {
				s.yieldPoint()
			}

			name := r.shownFile(m)
			if !sel.Confirm.Confirm(question(name)) {
				continue
			}

			records, ra, err := s.searchRecords(vol, r, m)
			if err != nil {
				return err
			}

			if err := visit(SearchedFile{Name: name, Records: records, Format: uint8(ra.Format), Attributes: streamAttributes(ra.Format, ra.Attributes)}); err != nil {
				return err
			}

			sel.Confirm.acted(name)
		}

		return nil
	})
}

// readSelectedTapeFiles is ReadSelectedFiles for n, a name on a labeled
// tape: the files TapeFiles finds, each read through and named as a
// tape's ("MUA0:[]T.TXT;1"), a VFC record's control left out, as VMS
// 7.1's APPEND MUA0:T.TXT [.BACK]APP.TXT appended T.TXT's lines
// (testdata/rms200's C06). The file selection qualifiers' dates and
// owner aren't looked at, a tape having none of them (unconfirmed);
// /CONFIRM asks of each.
func (s *Session) readSelectedTapeFiles(n TapeName, sel FileSelection, question func(name string) string, visit func(SearchedFile) error) error {
	files, err := s.TapeFilesWaiting(n)
	if err != nil {
		return err
	}

	for i, e := range files {
		if sel.Confirm.Quit() {
			return nil
		}

		if i > 0 {
			s.yieldPoint()
		}

		name := n.Spec(e.Name, e.Version)
		if !sel.Confirm.Confirm(question(name)) {
			continue
		}

		records, err := s.ReadTapeFile(n.Device, e)
		if err != nil {
			return err
		}

		fat := e.Attributes.RecordAttributes
		if fat[0]&0x0F == fatVFC {
			skip := int(fat[15])
			if skip == 0 {
				skip = 2
			}

			for j, r := range records {
				records[j] = r[min(skip, len(r)):]
			}
		}

		if err := visit(SearchedFile{Name: name, Records: records, Format: fat[0] & 0x0F, Attributes: streamAttributes(ondisk.RecordFormat(fat[0]&0x0F), fat[1]&^fatNoSpan)}); err != nil {
			return err
		}

		sel.Confirm.acted(name)
	}

	return nil
}

// hostRecordFormat is a host text file's record format as APPEND and
// SEARCH see it: Stream_LF, what COPY gives a file it copies from the
// host, so that a host file and its copy are alike to APPEND.
const hostRecordFormat = uint8(ondisk.RecordFormatStreamLF)

// selectedHostFile is the host file specText names, when it names one
// with no wildcard: a host path ("/" or "\" in it, or /HOST's side), or
// any name when the default directory is on the host. A wildcard is left
// to the volume's search, as before.
func (s *Session) selectedHostFile(specText string) (FileLocation, bool) {
	if strings.ContainsAny(specText, "*%") {
		return FileLocation{}, false
	}

	loc, err := s.Locate(specText, false)
	if err != nil || !loc.Host {
		return FileLocation{}, false
	}

	return loc, true
}

// readSelectedHostFile is ReadSelectedFiles for one host file, loc: its
// lines as a sequential file's records, its name in double quotes. Its
// record format is Stream_LF with no record attributes, as COPY makes a
// file it copies from the host (hostRecordFormat). The file selection qualifiers see it as
// HostSelectFile does, and one they leave out is a file left out, as a
// volume's is.
func (s *Session) readSelectedHostFile(loc FileLocation, specText string, sel FileSelection, question func(name string) string, visit func(SearchedFile) error) error {
	if s.hostSelected(loc.Name, sel) != nil {
		return &NotFoundError{Spec: specText, LeftOut: true}
	}

	name := QuoteHost(loc.Name)
	if !sel.Confirm.Confirm(question(name)) {
		return nil
	}

	records, _, err := s.ReadRecordFile(loc, TextRecords)
	if err != nil {
		return err
	}

	if err := visit(SearchedFile{Name: name, Host: loc.Name, Records: records, Format: hostRecordFormat}); err != nil {
		return err
	}

	sel.Confirm.acted(name)

	return nil
}

// searchRecords reads the file m's records: each record's data, an
// indexed file's records as TYPE shows them.
func (s *Session) searchRecords(vol *volume.Volume, r resolvedSpec, m filespec.Match) (records [][]byte, ra ondisk.RecAttr, err error) {
	// SEARCH is one of the file's openers while it reads, sharing it with
	// readers and writers alike, as TYPE does (readhold.go).
	hold, err := s.holdToRead(r.Spec.Device, m, typeSharing, r.shownFile(m))
	if err != nil {
		return nil, ra, err
	}

	defer releaseRead(hold)

	if _, err := s.openChecked(vol, m, security.Read, r.shownFile(m)); err != nil {
		return nil, ra, err
	}

	f := hold.file

	ra = f.Header.RecordAttributes

	if isIndexed(f) {
		var buf bytes.Buffer
		if err := writeIndexedRecords(&buf, f); err != nil {
			return nil, ra, err
		}

		return bytes.Split(bytes.TrimSuffix(buf.Bytes(), []byte("\n")), []byte("\n")), ra, nil
	}

	reader, err := odsrms.NewReader(f)
	if err != nil {
		return nil, ra, err
	}

	// A VFC record's fixed control area isn't its text.
	skip := 0
	if ra := f.Header.RecordAttributes; ra.Format == ondisk.RecordFormatVFC {
		skip = int(ra.VfcSize)
		if skip == 0 {
			skip = 2
		}
	}

	// A large file's records give the machine up now and then (yield.go);
	// the claim keeps a writer out meanwhile.
	y := s.blocks()

	for {
		rec, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return records, ra, nil
		}

		if err != nil {
			return records, ra, err
		}

		records = append(records, append([]byte(nil), rec[min(skip, len(rec)):]...))
		y.tick()
	}
}

// RecordFormatOf is the record format and record attributes of the file
// specText names (the first a search finds), as SearchedFile has them,
// for APPEND's output; ok is false when there is none the process may
// read.
func (s *Session) RecordFormatOf(specText string) (format, attributes uint8, ok bool) {
	// A host file is a text file, as readSelectedHostFile reads one.
	if loc, host := s.selectedHostFile(specText); host {
		if _, err := s.HostStat(loc.Name); err != nil {
			return 0, 0, false
		}

		return hostRecordFormat, 0, true
	}

	_ = s.firstSpec(specText, func(vol *volume.Volume, r resolvedSpec) error {
		matches, err := s.globChecked(vol, r.Spec)
		if err != nil || len(matches) == 0 {
			return err
		}

		f, err := s.openChecked(vol, matches[0], security.Read, r.shownFile(matches[0]))
		if err != nil {
			return err
		}

		ra := f.Header.RecordAttributes
		format, attributes, ok = uint8(ra.Format), uint8(ra.Attributes), true

		return nil
	})

	return format, attributes, ok
}
