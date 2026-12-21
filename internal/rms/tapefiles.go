package rms

import (
	"bytes"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/tucats/govax/internal/ansilabel"
)

// A labeled tape's files as the DCL utilities see them (Phase 200,
// Decisions 2 and 4): a name on a tape found, its files listed and
// chosen, a file's records read and written through the tape ACP
// (tapeacp.go) and the record layer (tapestream.go).

// TapeName is a file specification on a labeled tape, split.
type TapeName struct {
	// Device is the drive (its mount table key, "MUA0"), and Shown the
	// device as a message shows it ("MUA0:").
	Device string
	Shown  string

	// Name and Type are the file's name and type, without the dot, in
	// upper case (either may hold wildcards), and Version its version as
	// written, without the semicolon: "" for none.
	Name, Type, Version string

	// HasVersion says the specification had a semicolon (";" alone a
	// version of 0).
	HasVersion bool
}

// File is the file NAME.TYPE the name names, without its version.
func (n TapeName) File() string { return n.Name + "." + n.Type }

// Wild reports whether the name or type has a wildcard.
func (n TapeName) Wild() bool { return strings.ContainsAny(n.File(), "*%") }

// Spec is the full specification of the file name on n's tape at
// version v, as a message names it: "MUA0:[]T.TXT;1" (VMS 7.1's COPY,
// testdata/tp197's F01). A tape's directory is "[]".
func (n TapeName) Spec(name string, v int) string {
	return n.Shown + "[]" + name + ";" + strconv.Itoa(v)
}

// TapeNameOf reports whether text names a file on a labeled tape (a
// drive with a labeled mount, after the logical names are translated),
// and splits it. The directory part, if any, is not looked at: a tape
// has none (unconfirmed what VMS makes of one: testdata/rms200's C02).
func (s *Session) TapeNameOf(text string) (TapeName, bool) {
	if s == nil || s.Mounts == nil {
		return TapeName{}, false
	}

	fs, err := translateSpec(s.Logicals, text)
	if err != nil || len(fs) == 0 || fs[0].Permanent != nil {
		return TapeName{}, false
	}

	f, sts := scanName(fs[0].Spec)
	if sts != 0 || f.Dev == "" {
		return TapeName{}, false
	}

	key := normalizeDeviceName(f.Dev)

	m, ok := s.Mounts.TapeMounted(key)
	if !ok || !m.Labeled() {
		return TapeName{}, false
	}

	n := TapeName{
		Device:     key,
		Shown:      strings.ToUpper(strings.TrimSuffix(f.Dev, ":")) + ":",
		Name:       strings.ToUpper(f.Name),
		Type:       strings.ToUpper(strings.TrimPrefix(f.Type, ".")),
		HasVersion: strings.HasPrefix(f.Ver, ";") || strings.HasPrefix(f.Ver, "."),
	}

	if n.HasVersion {
		n.Version = f.Ver[1:]
	}

	return n, true
}

// onTape reports whether text names a file on a labeled tape.
func (s *Session) onTape(text string) bool {
	_, ok := s.TapeNameOf(text)

	return ok
}

// TapeEntry is a file on a labeled tape, as a list of the tape gives it.
type TapeEntry struct {
	TapeFileInfo

	// Attributes are the file's attributes (TapeFile.Attributes), and
	// Blocks its blocks, its EOF1's count.
	Attributes ACPAttributes
	Blocks     int
}

// TapeACPFiles lists every file on the labeled tape mounted on device,
// from its beginning, each with its attributes and its EOF1's block
// count; INITIALIZE's empty file isn't one. The tape is left at the end
// of the volume.
func (t *MountTable) TapeACPFiles(device string) ([]TapeEntry, error) {
	_, acp, u, err := t.labeledMount(device)
	if err != nil {
		return nil, err
	}

	if acp.open != nil {
		return nil, ErrACPAccessConflict
	}

	if err := seekFile(u, 1); err != nil {
		return nil, err
	}

	var files []TapeEntry

	for index := 1; ; index++ {
		h, end, err := readHeaders(u)
		if err != nil {
			return nil, err
		}

		if end {
			acp.next = index

			return files, nil
		}

		// Past the data's tape mark to the trailers, EOF1 first.
		if err := skipMarks(u, 1); err != nil {
			return nil, err
		}

		blocks := 0

		r, err := u.Read(false, MaxTapeRead)
		if err != nil {
			return nil, err
		}

		if r.Outcome == TapeOK {
			if l, perr := ansilabel.Parse(r.Data); perr == nil {
				if h1, ok := l.(*ansilabel.Header1); ok {
					blocks = h1.BlockCount
				}
			}

			if err := skipMarks(u, 1); err != nil {
				return nil, err
			}
		}

		if h.empty() {
			continue
		}

		files = append(files, TapeEntry{
			TapeFileInfo: infoOf(tapeEntry{index: index, hdrs: h}),
			Attributes:   tapeAttributes(h),
			Blocks:       blocks,
		})
	}
}

// TapeFiles are the files on n's tape that n names, in their order on
// the tape: by name and type, wildcards matching as on a disk, and by
// version, "*" every one, a number above 0 that version, and none or 0
// the first file of each name on the tape (a negative version matches
// none, as the ACP's lookup has it; the probe's C05 asks VMS). Nothing
// matching is a *NotFoundError.
func (s *Session) TapeFiles(n TapeName) ([]TapeEntry, error) {
	all, err := s.Mounts.TapeACPFiles(n.Device)
	if err != nil {
		return nil, err
	}

	var (
		chosen []TapeEntry
		seen   = map[string]bool{}
	)

	for _, e := range all {
		if !WildMatch(n.File(), e.Name) {
			continue
		}

		switch v := n.Version; {
		case v == "*":
		case v == "" || v == "0":
			if seen[e.Name] {
				continue
			}

			seen[e.Name] = true
		default:
			want, err := strconv.Atoi(v)
			if err != nil || want != e.Version {
				continue
			}
		}

		chosen = append(chosen, e)
	}

	if len(chosen) == 0 {
		return nil, &NotFoundError{Spec: n.Shown + "[]" + n.File()}
	}

	return chosen, nil
}

// ReadTapeFile reads every record of e, a file on device's tape, as
// RMS's $GET gives them (TapeStream.Get).
func (s *Session) ReadTapeFile(device string, e TapeEntry) (_ [][]byte, err error) {
	f, err := s.Mounts.TapeACPAccess(device, e.TapeFileInfo, TapeAccess{Today: tapeToday()})
	if err != nil {
		return nil, err
	}

	defer func() {
		if derr := f.Deaccess(); err == nil {
			err = derr
		}
	}()

	st, err := f.Stream()
	if err != nil {
		return nil, err
	}

	var records [][]byte

	for {
		rec, err := st.Get()
		if errors.Is(err, ErrACPEndOfFile) {
			return records, nil
		}

		if err != nil {
			return records, err
		}

		records = append(records, bytes.Clone(rec))
	}
}

// TapeWrite is a file a utility writes on a tape.
type TapeWrite struct {
	// Name is the file's NAME.TYPE, and Version its version, 0 for the
	// ACP's choice (version 1).
	Name    string
	Version int

	// Attributes are its record attributes ($FATDEF's 32 bytes).
	Attributes [32]byte

	// NoExpiration gives the file no expiration date, as RMS's create
	// gave the files COPY wrote under their own names; without it the
	// file expires the day it is made, as the file COPY wrote under a
	// name of its output's did (testdata/tp197's files.tap: TP197T.TXT
	// none, TP197_A_LONGER_NAME.TXT the creation date).
	NoExpiration bool
}

// WriteTapeFile writes records as a new file at the end of the volume
// on device's tape, and gives its info. A record the file's blocks
// can't hold is ErrTapeRecordSize, the file left as written so far.
func (s *Session) WriteTapeFile(device string, w TapeWrite, records [][]byte) (_ TapeFileInfo, err error) {
	m, ok := s.Mounts.TapeMounted(device)
	if !ok || !m.Labeled() {
		return TapeFileInfo{}, ErrTapeNotLabeled
	}

	if !m.Writable {
		return TapeFileInfo{}, ErrACPWriteLocked
	}

	c := TapeCreate{
		Name:             w.Name + ";" + strconv.Itoa(w.Version),
		Attributes:       &ACPAttributes{RecordAttributes: w.Attributes},
		RecordAttributes: true,
		Expiration:       w.NoExpiration,
		Today:            tapeToday(),
	}

	f, info, err := s.Mounts.TapeACPCreate(device, c, true)
	if err != nil {
		return TapeFileInfo{}, err
	}

	defer func() {
		if derr := f.Deaccess(); err == nil {
			err = derr
		}
	}()

	st, err := f.Stream()
	if err != nil {
		return info, err
	}

	for _, rec := range records {
		if err := st.Put(rec); err != nil {
			_ = st.Flush()

			return info, err
		}
	}

	return info, st.Flush()
}

// tapeToday is the date a utility's tape file is made, by the host's
// clock, as a disk file the utilities make is dated.
func tapeToday() ansilabel.Date { return ansilabel.DateOf(time.Now()) }

// tapeFileAttributes are the record attributes a tape file copied from
// a disk file with attributes fat gets: the disk file's format,
// attributes, record size, bucket and control sizes, largest record, and
// default extension, its end of file set as RMS sets a tape file's
// (EFBLK 1, FFBYTE 0, HIBLK 0), as VMS 7.1's COPY wrote HDR3 for
// testdata/tp197's files.
func tapeFileAttributes(fat [32]byte) [32]byte {
	var out [32]byte

	copy(out[0:4], fat[0:4])     // RTYPE, RATTRIB, RSIZE
	copy(out[14:20], fat[14:20]) // BKTSIZE, VFCSIZE, MAXREC, DEFEXT
	out[10] = 1                  // EFBLK's low word (the high word first)

	return out
}
