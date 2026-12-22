package rms

import (
	"bytes"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/tucats/govax/internal/ansilabel"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/ods2/ondisk"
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

	// Dir is the directory a create names the file with, as COPY's
	// OPENOUT does: the specification's own, else the default
	// directory's ("[RMS200]", testdata/rms200's C01). A tape keeps no
	// directories; the name's is ignored otherwise.
	Dir string
}

// OpenSpec is the file name, at version v, as a create on the tape
// names it: "MUA0:[RMS200]M.TXT;1" (testdata/rms200's C01, F01).
func (n TapeName) OpenSpec(name string, v int) string {
	return n.Shown + n.Dir + name + ";" + strconv.Itoa(v)
}

// File is the file NAME.TYPE the name names, without its version.
func (n TapeName) File() string { return n.Name + "." + n.Type }

// Wild reports whether the name or type has a wildcard.
func (n TapeName) Wild() bool { return strings.ContainsAny(n.File(), "*%") }

// Spec is the full specification of the file name on n's tape at
// version v, as a message names it: "MUA0:[]T.TXT;1" (VMS 7.1's COPY,
// testdata/tp197's F01). A tape's directory is "[]".
func (n TapeName) Spec(name string, v int) string {
	return n.Shown + "[]" + ansilabel.ShownName(name) + ";" + strconv.Itoa(v)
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
	if sts != 0 {
		return TapeName{}, false
	}

	// A name with no device is on the default's: a tape, after SET
	// DEFAULT MUA0:[] (VMS 7.1's DIRECTORY listed the tape then,
	// testdata/rms200's C06).
	if f.Dev == "" {
		defaults, err := defaultSpecs(s.Logicals, s.Default)
		if err != nil || len(defaults) == 0 || defaults[0].Device == "" {
			return TapeName{}, false
		}

		f.Dev = strings.TrimSuffix(defaults[0].Device, ":") + ":"
	}

	key := normalizeDeviceName(f.Dev)

	m, ok := s.lookupTape(key)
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

	n.Dir = strings.ToUpper(f.Dir)
	if n.Dir == "" {
		n.Dir = "[000000]"
		if len(s.Default.Dirs) > 0 {
			n.Dir = "[" + strings.Join(s.Default.Dirs, ".") + "]"
		}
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
	m, acp, u, err := t.readyMount(device)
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
			acp.at(index)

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
			TapeFileInfo: infoOf(tapeEntry{index: index, hdrs: h}, m.Relative),
			Attributes:   tapeAttributes(h),
			Blocks:       blocks,
		})
	}
}

// Search reports whether n names files by a wildcard: in its name or
// type, or the version "*".
func (n TapeName) Search() bool { return n.Wild() || n.Version == "*" }

// matchesVersion reports whether a file of version v answers n's
// version: any for none or 0 (the ACP's rule, testdata/ans199), every
// one for "*", else that version alone.
func (n TapeName) matchesVersion(v int) bool {
	switch n.Version {
	case "", "0", "*":
		return true
	}

	want, err := strconv.Atoi(n.Version)

	return err == nil && want == v
}

// TapeFiles are the files on n's tape that n names, in the order VMS
// 7.1's search of a tape gave them (testdata/rms200's C02): from the
// file the tape is at to the end of the volume (of a volume set, the
// set), then from its beginning (walkSet). A search (a wildcard, or the
// version "*") gives every file it matches and leaves the tape where it
// started, so the next search starts there too; a lookup without one
// gives the first match and leaves the tape at it. Nothing matching is
// a *NotFoundError; a volume of the set needed is a *TapeVolumeNeeded,
// and TapeFiles is called again once it is there.
func (s *Session) TapeFiles(n TapeName) ([]TapeEntry, error) {
	if err := s.reachTape(n.Device); err != nil {
		return nil, err
	}

	start := s.Mounts.tapeNext(n.Device)

	chosen, err := s.tapeFilesFrom(n, start, n.Search(), true)
	if err != nil {
		return nil, err
	}

	switch {
	case len(chosen) == 0:
		s.Mounts.setTapeNext(n.Device, start)

		return nil, &NotFoundError{Spec: n.Shown + "[]" + n.File() + ";" + n.Version, Tape: true}
	case n.Search():
		s.Mounts.setTapeNext(n.Device, start)
	default:
		s.Mounts.setTapeNext(n.Device, chosen[0].place())

		if _, acp, _, err := s.Mounts.labeledMount(n.Device); err == nil {
			acp.lookups++
		}
	}

	return chosen, nil
}

// TapeFilesWaiting is TapeFiles for a utility: each volume of a set
// the walk needs is waited for (commandVolume) rather than returned.
func (s *Session) TapeFilesWaiting(n TapeName) (files []TapeEntry, err error) {
	err = s.commandVolume(func() (err error) {
		files, err = s.TapeFiles(n)

		return err
	})

	return files, err
}

// TapeLookups counts the lookups by name of one file on the labeled
// tape spec names (TapeFiles without a wildcard: F$FILE_ATTRIBUTES's,
// COPY's, a program's $OPEN), and ok is false when spec isn't on one.
// A wildcard F$SEARCH of a tape ends when the count has changed since
// its first call: VMS 7.1's F$SEARCH of MUA0:*.*;* and of MUA2:*.*
// each found one file when F$FILE_ATTRIBUTES had looked that file up
// between the calls (testdata/rms200's C08 and F01), though TYPE's
// $SEARCH and $OPEN of S*.TXT went on to every file (C04). Unconfirmed
// beyond those: that any lookup by name ends it.
func (s *Session) TapeLookups(spec string) (count int, ok bool) {
	n, ok := s.TapeNameOf(spec)
	if !ok {
		return 0, false
	}

	_, acp, _, err := s.Mounts.labeledMount(n.Device)
	if err != nil {
		return 0, false
	}

	return acp.lookups, true
}

// tapeFilesFrom are the files on n's tape that n names, from the file
// at start to the end of the volume or set, then from its beginning
// (walkSet): every match when every is true, else the first. The tape's
// place is where it was before (reading the labels moves it), also when
// a volume is needed, so that the call made again asks the same. A
// search that goes on (not fresh) takes the files its first call found.
func (s *Session) tapeFilesFrom(n TapeName, start tapePlace, every, fresh bool) ([]TapeEntry, error) {
	var stop func(TapeEntry) bool
	if !every {
		stop = n.matches
	}

	was := s.Mounts.tapeNext(n.Device)
	all, err := s.Mounts.walkSet(n.Device, n.File()+";"+n.Version+strconv.FormatBool(every), start, stop, fresh)

	s.Mounts.setTapeNext(n.Device, was)

	if err != nil {
		return nil, err
	}

	var chosen []TapeEntry

	for _, e := range all {
		if !n.matches(e) {
			continue
		}

		chosen = append(chosen, e)

		if !every {
			break
		}
	}

	return chosen, nil
}

// matches reports whether e is a file n names. A name is matched as it
// is and as it is shown: "*.*" takes a name without a period, shown
// "NAME"., and "A*.*" doesn't (VMS 7.1, testdata/rms200's B02).
func (n TapeName) matches(e TapeEntry) bool {
	named := WildMatch(n.File(), e.Name) || WildMatch(n.File(), ansilabel.ShownName(e.Name))

	return named && n.matchesVersion(e.Version)
}

// place is e's place in its volume set.
func (e TapeEntry) place() tapePlace {
	return tapePlace{relative: max(e.Relative, 1), index: e.Index}
}

// tapeNext is the place of the file the labeled tape on device is at or
// before, where the ACP's next lookup starts: on a volume set, a place
// on a volume not loaded after a search that went on to others; the
// first file for none.
func (t *MountTable) tapeNext(device string) tapePlace {
	if m, acp, _, err := t.labeledMount(device); err == nil {
		relative := acp.nextVolume
		if relative == 0 {
			relative = max(m.Relative, 1)
		}

		return tapePlace{relative: relative, index: acp.next}
	}

	return setStart
}

// setTapeNext makes the file at p the place of the labeled tape on
// device for the ACP's next lookup.
func (t *MountTable) setTapeNext(device string, p tapePlace) {
	if m, acp, _, err := t.labeledMount(device); err == nil {
		acp.at(p.index)

		if p.relative != max(m.Relative, 1) {
			acp.nextVolume = p.relative
		}
	}
}

// ReadTapeFile reads every record of e, a file on device's tape, as
// RMS's $GET gives them (TapeStream.Get). On a volume set, each volume
// it needs is waited for (commandVolume).
func (s *Session) ReadTapeFile(device string, e TapeEntry) (_ [][]byte, err error) {
	if err := s.reachTape(device); err != nil {
		return nil, err
	}

	var f *TapeFile

	err = s.commandVolume(func() (err error) {
		f, err = s.Mounts.TapeACPAccess(device, e.TapeFileInfo, TapeAccess{Today: s.Mounts.tapeToday()})

		return err
	})
	if err != nil {
		return nil, err
	}

	defer func() {
		if derr := s.commandVolume(f.Deaccess); err == nil {
			err = derr
		}
	}()

	st, err := f.Stream()
	if err != nil {
		return nil, err
	}

	var records [][]byte

	for {
		var rec []byte

		err := s.commandVolume(func() (err error) {
			rec, err = st.Get()

			return err
		})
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

// TapeCreateError is a tape file's create refused: the volume write
// locked, or attributes its blocks can't hold (ErrTapeBadAttributes),
// nothing written.
type TapeCreateError struct {
	Err error
}

func (e *TapeCreateError) Error() string { return "create: " + e.Err.Error() }

func (e *TapeCreateError) Unwrap() error { return e.Err }

// WriteTapeFile writes records as a new file at the end of the volume
// on device's tape, and gives its info. A create the ACP refuses is a
// *TapeCreateError; a record the file's blocks can't hold is
// ErrTapeRecordSize, the file left as written so far.
func (s *Session) WriteTapeFile(device string, w TapeWrite, records [][]byte) (_ TapeFileInfo, err error) {
	if err := s.reachTape(device); err != nil {
		return TapeFileInfo{}, err
	}

	m, ok := s.lookupTape(device)
	if !ok || !m.Labeled() {
		return TapeFileInfo{}, ErrTapeNotLabeled
	}

	if !m.Writable {
		return TapeFileInfo{}, &TapeCreateError{Err: ErrACPWriteLocked}
	}

	c := TapeCreate{
		Name:             w.Name + ";" + strconv.Itoa(w.Version),
		Attributes:       &ACPAttributes{RecordAttributes: w.Attributes},
		RecordAttributes: true,
		Expiration:       w.NoExpiration,
		Today:            s.Mounts.tapeToday(),
	}

	f, info, err := s.Mounts.TapeACPCreate(device, c, true)
	if errors.Is(err, ErrACPWriteLocked) || errors.Is(err, ErrTapeBadAttributes) {
		return TapeFileInfo{}, &TapeCreateError{Err: err}
	}

	if err != nil {
		return TapeFileInfo{}, err
	}

	defer func() {
		if derr := s.commandVolume(f.Deaccess); err == nil {
			err = derr
		}
	}()

	st, err := f.Stream()
	if err != nil {
		return info, err
	}

	// On a volume set, each volume the file goes on to is waited for
	// (commandVolume): a record that waits is taken once.
	for _, rec := range records {
		if err := s.commandVolume(func() error { return st.Put(rec) }); err != nil {
			_ = s.commandVolume(st.Flush)

			return info, err
		}
	}

	return info, s.commandVolume(st.Flush)
}

// WriteTapeText writes records, lines of text, as a new file n names on
// its tape, and gives the file's full name ("MUA0:[]NEW.TXT;1"): DCL's
// CREATE of a file on a tape, which VMS 7.1 made variable-length with
// carriage-return carriage control, no longest record, expiring the day
// it was made (testdata/rms200's C06, NEW.TXT on scratch.tap). A
// wildcard is RMS$_WLD's *NameError.
func (s *Session) WriteTapeText(n TapeName, records [][]byte) (string, error) {
	if n.Wild() || n.Version == "*" {
		return "", &NameError{Spec: n.File(), Status: rmsWildcardError}
	}

	version := 0
	if v, ok := parseOpenVersion(n.Version); ok {
		version = int(v)
	}

	w := TapeWrite{Name: n.File(), Version: version, Attributes: tapeFAT(byte(ondisk.RecordFormatVariable), byte(ondisk.AttrImpliedCC), 0, 0)}

	info, err := s.WriteTapeFile(n.Device, w, records)
	if err != nil {
		return "", err
	}

	return n.Spec(info.Name, info.Version), nil
}

// tapeNow is the system's time (MountTable.Clock), the host's when it
// has none.
func (t *MountTable) tapeNow() time.Time {
	if t != nil && t.Clock != nil {
		return vmsdef.GoTime(t.Clock())
	}

	return time.Now()
}

// tapeToday is the date a tape file RMS or a utility makes or reads is
// given, by the system's clock, as the ACP's own functions date theirs.
func (t *MountTable) tapeToday() ansilabel.Date { return ansilabel.DateOf(t.tapeNow()) }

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

	out[1] = copyCarriageControl(ondisk.RecordFormat(fat[0]&0x0F), fat[1])

	return out
}
