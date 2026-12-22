package rms

import (
	"encoding/binary"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/tucats/govax/internal/ansilabel"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/ods2/ondisk"
)

// The tape ACP's file functions (docs/planning/PHASE-199 - ANSI tape
// volumes.md, subtask 4, Decision 2).
//
// A labeled tape holds its files one after another, each as header
// labels, its data blocks, and trailer labels, a tape mark after each
// part, and two tape marks after the last file's trailers (the File
// Applications guide, 1.3.1.5; testdata/tp197's files.tap):
//
//	VOL1 [VOL2] HDR1 HDR2 HDR3 HDR4 TM data TM EOF1 EOF2 EOF3 EOF4 TM
//	            HDR1 ... TM data TM EOF1 ... TM TM
//
// The ACP finds the k-th file's header labels from the beginning of
// the tape: past the volume labels for the first, past 3(k-1) tape
// marks for any other. So the ACP keeps no position of its own but the
// file it is at or before (tapeACP.next) and the file accessed, and
// finds its place on the reel anew for each function that moves to a
// file. The tape has one position, the drive's (TapeUnit), and one
// file accessed at a time, as VMS's magtape ACP allows.
//
// The empty file INITIALIZE writes (its sequence number 0 and no name)
// is no file to a lookup, and the first file created takes its place.
//
// A file's ID is (its file sequence number, its file section number,
// the relative volume number), Decision 6 (unconfirmed): FileID's Num,
// Seq, and Rvn.

// The tape ACP's own failures. A function that needs the tape and finds
// the drive refusing it fails with the unit's outcome as a *TapeError.
var (
	// ErrTapeNotLabeled is an ACP function on a tape that isn't mounted
	// as a labeled volume.
	ErrTapeNotLabeled = errors.New("rms: the tape isn't a labeled volume") // SS$_DEVNOTMOUNT

	// ErrTapeNotExpired is a create, or a write access, over a file
	// whose expiration date hasn't come, without MOUNT/OVERRIDE=
	// EXPIRATION.
	ErrTapeNotExpired = errors.New("rms: the file has not expired") // SS$_FILNOTEXP

	// ErrTapeFileWriting is a read of a file being written, which the
	// magtape ACP refuses until the file is closed, rewound, or
	// backspaced (the I/O manual's MAGNETIC_TAPE.MAR).
	ErrTapeFileWriting = errors.New("rms: the file is being written") // SS$_ILLIOFUNC

	// ErrTapeBadName is a name a tape can't keep, or a lookup can't look
	// for: none at all, or a wildcard without FIB$M_WILD.
	ErrTapeBadName = errors.New("rms: not a tape file name") // SS$_BADFILENAME

	// ErrTapeNoMoreFiles is a wildcard lookup's that goes on (its
	// context nonzero) and finds nothing more.
	ErrTapeNoMoreFiles = errors.New("rms: no more files") // SS$_NOMOREFILES

	// ErrTapeFileAccessed is a function that moves to another file, or
	// accesses one, while a file is accessed.
	ErrTapeFileAccessed = errors.New("rms: a file is accessed") // SS$_FILALRACC

	// ErrTapeBeginningOfFile is a space back past a file's first block.
	ErrTapeBeginningOfFile = errors.New("rms: beginning of file") // SS$_BEGOFFILE

	// ErrTapeBadAttributes is a create whose record attributes the
	// volume's blocks can't hold (tapeAttributesFit).
	ErrTapeBadAttributes = errors.New("rms: the record attributes don't fit the blocks") // SS$_BADATTRIB
)

// TapeError is a tape ACP function that the drive refused, or that met
// what it can't go past: the unit's outcome.
type TapeError struct {
	Outcome TapeOutcome
}

func (e *TapeError) Error() string { return "rms: tape: " + e.Outcome.String() }

// tapeACP is a labeled volume's ACP state (this file's comment).
type tapeACP struct {
	// next is the index (from 1) of the file the tape is at or before:
	// where a lookup from the current position starts.
	next int

	// open is the file accessed, nil for none.
	open *TapeFile

	// lookups counts the lookups by name of one file (TapeFiles without
	// a wildcard), which end a wildcard F$SEARCH of the tape
	// (TapeLookups).
	lookups int

	// pending is the switch of volumes under way (tapeset.go), nil for
	// none.
	pending *volumeSwitch

	// nextVolume is the relative volume of a volume set next is on, 0
	// for the volume loaded: a search leaves the place where it started,
	// though it went on to other volumes (tapePlace).
	nextVolume int

	// walk is a walk of the set under way, waiting for a volume, and
	// listing the last walk of every file, for a search that goes on
	// (tapeset.go); a file created forgets both.
	walk    *setWalk
	listing *setListing

	// lost says the reel in the drive isn't the volume the mount names:
	// a switch of volumes was given up after the volume's reel was
	// unloaded (TapeAbandonSwitch). The next function that reads or
	// writes the tape asks for the mount's volume again (readyMount).
	lost bool
}

// at makes the file index of the volume loaded the place a lookup from
// the current position starts.
func (a *tapeACP) at(index int) {
	a.next, a.nextVolume = index, 0
}

// tapeHeaders are a file's header labels, as read from the tape.
type tapeHeaders struct {
	h1 ansilabel.Header1
	h2 *ansilabel.Header2
	h3 *ansilabel.Header3
	h4 *ansilabel.Header4
}

// name is the file's name, HDR1's identifier and HDR4's rest.
func (h tapeHeaders) name() string {
	rest := ""
	if h.h4 != nil {
		rest = h.h4.NameRest
	}

	return ansilabel.JoinName(h.h1.FileID, rest)
}

// empty reports whether the file is INITIALIZE's empty one.
func (h tapeHeaders) empty() bool {
	return h.h1.Sequence == 0 && strings.TrimSpace(h.h1.FileID) == ""
}

// id is the file's ID (Decision 6).
func (h tapeHeaders) id(relative int) FileID {
	return FileID{Num: uint16(h.h1.Sequence), Seq: uint16(h.h1.Section), Rvn: uint8(max(relative, 1))}
}

// TapeFileInfo is what a lookup or a create says of a file.
type TapeFileInfo struct {
	// ID is the file's ID (Decision 6), and Index its place on the tape,
	// from 1, which a wildcard lookup's context keeps. On a volume set,
	// Relative is the relative volume it starts on, Index its place
	// there, and ID's third part Relative too (VMS 7.1 gave SMALL.DAT,
	// on RMS202, the ID (2,1,2): testdata/rms200b's D01).
	ID       FileID
	Index    int
	Relative int

	// Name is the file's name as its labels hold it, Version its version,
	// and Spec the name and version as the ACP returns them
	// (ansilabel.SpecOf).
	Name    string
	Version int
	Spec    string
}

// TapeLookup is what IO$_ACCESS looks for (VMS 7.1's rules, held to
// testdata/ans199's A and B cases).
type TapeLookup struct {
	// ByID looks the file up by its ID, else by Name: the caller's choice
	// by the FIB's directory ID, which VMS 7.1 left 0 for a lookup by
	// file ID and nonzero for one by name.
	ByID bool

	// Name is the file specification (p2) of a lookup by name. It needs
	// a version (";0" any, a negative one none), else
	// ErrACPBadVersion, and a wildcard needs Wild, else ErrTapeBadName,
	// as does no name at all; each said only once there is a file on the
	// tape to compare it with, an empty volume's lookup being
	// ErrACPNoSuchFile whatever it names.
	Name string

	// ID is the file ID a lookup by ID looks for: from the current
	// position on, or over the whole tape with FindFID (FIB$M_FINDFID).
	ID      FileID
	FindFID bool

	// Rewind says the lookup starts at the beginning of the tape
	// (FIB$V_REWIND), else at the current position.
	Rewind bool

	// Wild says the name may have wildcards (FIB$M_WILD in
	// FIB$W_NMCTL), and Context, a wildcard lookup's FIB$L_WCC, that it
	// goes on after the current file, to the end of the volume
	// (ErrTapeNoMoreFiles there); 0 starts afresh.
	Wild    bool
	Context int
}

// TapeAccess is how IO$_ACCESS!IO$M_ACCESS opens the file found.
type TapeAccess struct {
	// Write opens it for writing (FIB$M_WRITE): its data written over
	// from its beginning with Update (FIB$V_UPDATE), else after its end.
	Write, Update bool

	// Today is the date, for the expiration check of a write.
	Today ansilabel.Date
}

// TapeCreate is what IO$_CREATE asks.
type TapeCreate struct {
	// Name is the new file's specification (p2): its name and version.
	Name string

	// Rewind creates it at the beginning of the tape (FIB$V_REWIND), and
	// CurrentPosition at the current position (FIB$V_CURPOS); without
	// either, at the end of the volume.
	Rewind, CurrentPosition bool

	// Attributes are the file's attributes (p5): its record attributes,
	// which make HDR2 and HDR3, and its expiration date. Nil for none.
	// RecordAttributes says the list gave the record attributes: without
	// them a file has fixed records the size of a block, carriage-return
	// carriage control, as VMS 7.1 gave B.DAT (testdata/ans199's A03).
	// Expiration says the list gave the expiration date, 0 for none, as
	// RMS gave tp197's files' (testdata/tp197's files.tap); without it a
	// file expires the day it is created, as VMS 7.1's ACP wrote
	// ans199's.
	Attributes       *ACPAttributes
	RecordAttributes bool
	Expiration       bool

	// Today is the date, the file's creation date.
	Today ansilabel.Date

	// BlockSize is the file's block size, 0 for the mount's: RMS's
	// FAB$W_BLS (rmstape.go).
	BlockSize int

	// PrintControlKept says HDR2 gives a print file's form control as
	// kept in its records ('M'), as VMS 7.1's RMS did for a program's
	// $CREATE of VFC.DAT; COPY's VFC.TXT and DCL's DCL.TXT, with the
	// same attributes in HDR3, said carriage return (' ') (testdata/
	// rms200's rms.tap and scratch.tap). Why they differ is unconfirmed.
	PrintControlKept bool
}

// blockSizeFor is the block size of a file c creates on the volume m.
func (c TapeCreate) blockSizeFor(m TapeMount) uint32 {
	if c.BlockSize > 0 {
		return uint32(c.BlockSize)
	}

	return m.BlockSize
}

// TapeFile is a file accessed on a labeled tape.
type TapeFile struct {
	table *MountTable
	key   string
	info  TapeFileInfo
	hdrs  tapeHeaders

	// write says the file is open for writing.
	write bool

	// trailed says the trailer labels on the tape are the file's as it
	// stands: false from a create or a write until the trailers are
	// written (at IO$_DEACCESS, or when a rewind or space lets the file
	// be read).
	trailed bool

	// blocks is the file's blocks: those before the position for a
	// file read, and all of them for a file written.
	blocks int

	// atEnd says a read met the tape mark that ends the file's data.
	atEnd bool

	// given is the record attributes a create gave, nil for none: the
	// records are written by them, whether or not the labels hold them
	// (Stream; a mount /NOHDR3 writes no HDR3).
	given *[ansilabel.AttributesSize]byte

	// nextTo is the relative volume a $NXTVOL waits for (NextVolume,
	// tapeset.go), 0 for none.
	nextTo int
}

// Info is the file's TapeFileInfo.
func (f *TapeFile) Info() TapeFileInfo { return f.info }

// Writing reports whether the file is open for writing.
func (f *TapeFile) Writing() bool { return f.write }

// labeledMount is device's labeled mount and its ACP state, made at the
// first call.
func (t *MountTable) labeledMount(device string) (*TapeMount, *tapeACP, *TapeUnit, error) {
	key := normalizeDeviceName(device)

	m, ok := t.tapeMounts[key]
	if !ok || m.Foreign {
		return nil, nil, nil, ErrTapeNotLabeled
	}

	if m.acp == nil {
		m.acp = &tapeACP{next: 1}
	}

	return m, m.acp, t.TapeUnit(key), nil
}

// readyMount is labeledMount for a function that reads or writes the
// tape: when the reel in the drive isn't the mount's volume (lost), a
// *TapeVolumeNeeded for that volume, as askVolume asks for one, the
// function called again once the volume is there.
func (t *MountTable) readyMount(device string) (*TapeMount, *tapeACP, *TapeUnit, error) {
	m, acp, u, err := t.labeledMount(device)
	if err != nil || !acp.lost || acp.open != nil {
		return m, acp, u, err
	}

	return nil, nil, nil, t.askVolume(device, m, u, acp, m.Relative)
}

// tapeFailure is the error for a unit operation that ended as r with
// err.
func tapeFailure(r TapeResult, err error) error {
	if err != nil {
		return err
	}

	return &TapeError{Outcome: r.Outcome}
}

// seekFile positions u's reel at the header labels of the index-th file
// (from 1): past the volume labels for the first, past 3(index-1) tape
// marks for any other, which for one past the last file is between the
// two tape marks that end the volume.
func seekFile(u *TapeUnit, index int) error {
	if r := u.Rewind(); r.Outcome != TapeOK {
		return tapeFailure(r, nil)
	}

	if index > 1 {
		return skipMarks(u, 3*(index-1))
	}

	for {
		r, err := u.Read(false, MaxTapeRead)
		if err != nil {
			return err
		}

		if r.Outcome != TapeOK {
			return tapeFailure(r, nil)
		}

		if id := ansilabel.Identify(r.Data); id == "VOL1" || id == "VOL2" ||
			len(r.Data) == ansilabel.Size && string(r.Data[:3]) == "UVL" {
			continue
		}

		if r, err := u.SkipRecords(-1); err != nil || r.Outcome != TapeOK {
			return tapeFailure(r, err)
		}

		return nil
	}
}

// readHeaders reads the header labels at u's position and the tape mark
// after them. end says the position holds no file: the tape mark that
// ends the volume, read and backed over, or the end of the data.
func readHeaders(u *TapeUnit) (h tapeHeaders, end bool, err error) {
	found := false

	for {
		r, err := u.Read(false, MaxTapeRead)
		if err != nil {
			return h, false, err
		}

		switch r.Outcome {
		case TapeOK:
		case TapeMark:
			if !found {
				_, _ = u.SkipRecords(-1)

				return h, true, nil
			}

			return h, false, nil
		default:
			return h, true, nil
		}

		l, perr := ansilabel.Parse(r.Data)
		if perr != nil {
			if found {
				continue // a label VMS ignores (a user's)
			}

			return h, true, nil
		}

		switch v := l.(type) {
		case *ansilabel.Header1:
			h.h1, found = *v, true
		case *ansilabel.Header2:
			h.h2 = v
		case *ansilabel.Header3:
			h.h3 = v
		case *ansilabel.Header4:
			h.h4 = v
		}

		if !found {
			return h, true, nil
		}
	}
}

// skipMarks moves u's reel forward past n tape marks, record by record:
// not by skipping files, which stops at two tape marks in a row, as an
// empty file's data is (INITIALIZE's: HDR2 TM TM EOF1).
func skipMarks(u *TapeUnit, n int) error {
	for range n {
		r, err := u.SkipRecords(math.MaxInt32)
		if err != nil || r.Outcome != TapeMark {
			return tapeFailure(TapeResult{Outcome: TapeEndOfVolume}, err)
		}
	}

	return nil
}

// skipToNext moves u's reel from a file's data (just past its header
// labels' tape mark) to the next file's header labels.
func skipToNext(u *TapeUnit) error { return skipMarks(u, 2) }

// tapeEntry is one file of a scan.
type tapeEntry struct {
	index int
	hdrs  tapeHeaders
}

// scanFiles reads the header labels of every file from the index-th on,
// to the end of the volume, calling visit with each until it returns
// true; the tape is then in that file's data. It returns the index one
// past the last file when visit never stops it, the tape there.
func scanFiles(u *TapeUnit, from int, visit func(tapeEntry) bool) (int, bool, error) {
	if err := seekFile(u, from); err != nil {
		return 0, false, err
	}

	for index := from; ; index++ {
		h, end, err := readHeaders(u)
		if err != nil {
			return 0, false, err
		}

		if end {
			return index, false, nil
		}

		if visit(tapeEntry{index: index, hdrs: h}) {
			return index, true, nil
		}

		if err := skipToNext(u); err != nil {
			return 0, false, err
		}
	}
}

// infoOf is the TapeFileInfo of the file e, on relative volume relative
// of its set.
func infoOf(e tapeEntry, relative int) TapeFileInfo {
	name, v := e.hdrs.name(), e.hdrs.h1.Version()
	relative = max(relative, 1)

	return TapeFileInfo{ID: e.hdrs.id(relative), Index: e.index, Relative: relative, Name: name, Version: v, Spec: ansilabel.SpecOf(name, v)}
}

// matcher is the test a lookup makes of each file, and the error a name
// it can't look for gives once there is a file to compare it with.
func (l TapeLookup) matcher() (func(tapeHeaders) bool, error) {
	if l.ByID {
		return func(h tapeHeaders) bool { return h.id(1).Num == l.ID.Num }, nil
	}

	if l.Name == "" {
		return nil, ErrTapeBadName
	}

	spec, err := ansilabel.ParseFileSpec(l.Name)
	wildName := strings.ContainsAny(spec.Name, "*%") && !spec.ANSI

	switch {
	case err != nil || spec.Name == "", wildName && !l.Wild:
		return nil, ErrTapeBadName
	case !spec.HasVersion:
		return nil, ErrACPBadVersion
	}

	return func(h tapeHeaders) bool {
		name := h.name()
		if wildName && !WildMatch(spec.Name, name) || !wildName && spec.Name != name {
			return false
		}

		switch {
		case spec.WildVersion, spec.Version == 0:
			return true
		case spec.Version < 0:
			return false
		}

		return spec.Version == h.h1.Version()
	}, nil
}

// TapeACPLookup is IO$_ACCESS's lookup on the labeled tape mounted on
// device (TapeLookup): the first file l matches, from the beginning of
// the tape with Rewind; for a wildcard lookup that goes on, from the
// file after the current one to the end of the volume; for a lookup by
// ID, from the current position to the end, or over the whole tape
// with FindFID; and otherwise from the current position on to the end
// of the volume and then from its beginning back to where it started,
// as VMS 7.1 found A.DAT after C.DAT (testdata/ans199's A04).
// INITIALIZE's empty file never matches. The tape is left in the file's
// data, and the file is the current position's. It fails with
// ErrACPNoSuchFile when nothing matches (ErrTapeNoMoreFiles for a
// wildcard lookup that goes on), ErrACPAccessConflict while a file is
// accessed, and the name's error (TapeLookup's Name).
func (t *MountTable) TapeACPLookup(device string, l TapeLookup) (TapeFileInfo, error) {
	m, acp, u, err := t.readyMount(device)
	if err != nil {
		return TapeFileInfo{}, err
	}

	if acp.open != nil {
		return TapeFileInfo{}, ErrACPAccessConflict
	}

	match, nameErr := l.matcher()

	start, wrap, more := acp.next, !l.Rewind, false
	if l.Rewind {
		start = 1
	}

	switch {
	case l.ByID && l.FindFID:
		start, wrap = 1, false
	case l.ByID:
		wrap = false
	case l.Wild && l.Context != 0:
		start, wrap, more = acp.next+1, false, true
	}

	var (
		found  tapeEntry
		failed error
	)

	visit := func(stop int) func(tapeEntry) bool {
		return func(e tapeEntry) bool {
			if stop > 0 && e.index >= stop {
				return true
			}

			if e.hdrs.empty() {
				return false
			}

			if nameErr != nil {
				failed = nameErr

				return true
			}

			if match(e.hdrs) {
				found = e

				return true
			}

			return false
		}
	}

	_, ok, err := scanFiles(u, start, visit(0))
	if err == nil && failed == nil && !ok && wrap && start > 1 {
		_, ok, err = scanFiles(u, 1, visit(start))
		ok = ok && found.index > 0
	}

	switch {
	case err != nil:
		return TapeFileInfo{}, err
	case failed != nil:
		return TapeFileInfo{}, failed
	case (!ok || found.index == 0) && more:
		return TapeFileInfo{}, ErrTapeNoMoreFiles
	case !ok || found.index == 0:
		return TapeFileInfo{}, ErrACPNoSuchFile
	}

	acp.at(found.index)

	return infoOf(found, m.Relative), nil
}

// TapeACPAccess opens the file info names, which TapeACPLookup has just
// found (the tape in its data), as a's says. A write needs the file to
// have expired, unless the mount overrides it (ErrTapeNotExpired); one
// after its end reads its trailer for its block count and leaves the
// tape before the tape mark that ends its data.
func (t *MountTable) TapeACPAccess(device string, info TapeFileInfo, a TapeAccess) (*TapeFile, error) {
	m, acp, u, err := t.readyMount(device)
	if err != nil {
		return nil, err
	}

	if acp.open != nil {
		return nil, ErrACPAccessConflict
	}

	// A file of a volume set on a volume not loaded: that volume asked
	// for, and the access made again once it is there.
	if info.Relative != 0 && info.Relative != m.Relative {
		return nil, t.askVolume(device, m, u, acp, info.Relative)
	}

	// The labels again, the tape back at the file's start.
	if err := seekFile(u, info.Index); err != nil {
		return nil, err
	}

	h, end, err := readHeaders(u)
	if err != nil {
		return nil, err
	}

	if end {
		return nil, ErrACPNoSuchFile
	}

	f := &TapeFile{table: t, key: normalizeDeviceName(device), info: info, hdrs: h, write: a.Write, trailed: true}

	if a.Write {
		if !m.Writable {
			return nil, ErrACPWriteLocked
		}

		if !m.OverrideExpiration && a.Today.Before(h.h1.Expires) {
			return nil, ErrTapeNotExpired
		}

		if !a.Update {
			if err := f.toDataEnd(u); err != nil {
				return nil, err
			}
		}
	}

	acp.open = f
	acp.at(info.Index)

	return f, nil
}

// toDataEnd moves from the start of f's data to its end, before the
// tape mark after it, counting its blocks from its EOF1.
func (f *TapeFile) toDataEnd(u *TapeUnit) error {
	if err := skipMarks(u, 1); err != nil {
		return err
	}

	r, err := u.Read(false, MaxTapeRead)
	if err != nil {
		return err
	}

	if r.Outcome == TapeOK {
		if l, perr := ansilabel.Parse(r.Data); perr == nil {
			if h1, ok := l.(*ansilabel.Header1); ok {
				f.blocks = h1.BlockCount
			}
		}

		if r, err := u.SkipRecords(-1); err != nil || r.Outcome != TapeOK {
			return tapeFailure(r, err)
		}
	}

	// Back over the tape mark: the skip stops before it.
	if r, err := u.SkipRecords(-1); err != nil || r.Outcome != TapeMark {
		return tapeFailure(r, err)
	}

	return nil
}

// TapeACPCreate is IO$_CREATE on the labeled tape mounted on device: a
// file c names written at the end of the volume (after its last file,
// in place of INITIALIZE's empty one when that is all the tape holds),
// at its beginning with Rewind, or at the current position with
// CurrentPosition, what follows it on the tape lost: VMS 7.1 wrote K.DAT
// over C.DAT at the current position, though C.DAT's expiration date
// hadn't come (testdata/ans199's A09; that no create checks it,
// unconfirmed). Its name needs a version (ErrACPBadVersion). Its header
// labels are written (HDR1 and HDR2 alone for a mount /NOHDR3), and a
// tape mark; open says to open it for writing, else it is closed at
// once, empty. Its sequence number is one more than the file before
// it's, 1 for the first.
func (t *MountTable) TapeACPCreate(device string, c TapeCreate, open bool) (*TapeFile, TapeFileInfo, error) {
	m, acp, u, err := t.readyMount(device)
	if err != nil {
		return nil, TapeFileInfo{}, err
	}

	if acp.open != nil {
		return nil, TapeFileInfo{}, ErrACPAccessConflict
	}

	if !m.Writable {
		return nil, TapeFileInfo{}, ErrACPWriteLocked
	}

	spec, err := ansilabel.ParseFileSpec(c.Name)

	switch {
	case err != nil || spec.Wild || spec.Name == "":
		return nil, TapeFileInfo{}, ErrTapeBadName
	case !spec.HasVersion:
		return nil, TapeFileInfo{}, ErrACPBadVersion
	case c.RecordAttributes && c.Attributes != nil && !tapeAttributesFit(c.Attributes.RecordAttributes, int(c.blockSizeFor(*m))):
		return nil, TapeFileInfo{}, ErrTapeBadAttributes
	}

	// The files before the place, for the sequence number.
	var (
		before   []tapeEntry
		position = 1
	)

	switch {
	case c.Rewind:
	case c.CurrentPosition:
		position = acp.next
	}

	last, _, err := scanFiles(u, 1, func(e tapeEntry) bool {
		if !c.Rewind && !c.CurrentPosition || e.index < position {
			before = append(before, e)

			return false
		}

		return true
	})
	if err != nil {
		return nil, TapeFileInfo{}, err
	}

	if !c.Rewind && !c.CurrentPosition {
		position = last

		// INITIALIZE's empty file, alone on the tape, gives way.
		if n := len(before); n > 0 && before[n-1].hdrs.empty() {
			before, position = before[:n-1], n
		}
	}

	sequence := 1
	if n := len(before); n > 0 {
		sequence = before[n-1].hdrs.h1.Sequence + 1
	}

	version := max(spec.Version, 1)
	hdrs := m.newHeaders(spec.Name, version, sequence, c)

	if err := seekFile(u, position); err != nil {
		return nil, TapeFileInfo{}, err
	}

	labels := []ansilabel.Label{&hdrs.h1}
	if hdrs.h2 != nil {
		labels = append(labels, hdrs.h2)
	}

	if hdrs.h3 != nil {
		labels = append(labels, hdrs.h3)
	}

	if hdrs.h4 != nil {
		labels = append(labels, hdrs.h4)
	}

	if err := writeTapeLabels(u, labels); err != nil {
		return nil, TapeFileInfo{}, err
	}

	if err := writeTapeMark(u); err != nil {
		return nil, TapeFileInfo{}, err
	}

	// The name as given, though a mount /NOHDR3 keeps only its first 17
	// characters on the tape (VMS 7.1's result name, ans199's A10).
	info := infoOf(tapeEntry{index: position, hdrs: hdrs}, m.Relative)
	info.Name, info.Spec = spec.Name, ansilabel.SpecOf(spec.Name, version)
	f := &TapeFile{table: t, key: normalizeDeviceName(device), info: info, hdrs: hdrs, write: true}
	acp.open, acp.walk, acp.listing = f, nil, nil
	acp.at(position)

	if c.RecordAttributes && c.Attributes != nil {
		given := c.Attributes.RecordAttributes
		f.given = &given
	}

	if !open {
		return nil, info, f.Deaccess()
	}

	return f, info, nil
}

// systemCode is the system code VMS writes in HDR1 (testdata/tp197's
// files.tap).
const systemCode = "DECFILE11A"

// newHeaders are the header labels of a new file on m's volume, named
// name, of version v and sequence number sequence, as VMS 7.1 wrote them
// (testdata/tp197's files.tap, testdata/ans199's scratch.tap): HDR1 with
// the volume's label as the file set, section 1, created today, expiring
// today unless the attributes give the date, VMS's system code; HDR2 from
// the record attributes; HDR3 the record attributes as the create gave
// them (TapeCreate's RecordAttributes for none); HDR4 the rest of the
// name. A mount /NOHDR3 writes neither HDR3 nor HDR4, a long name cut to
// HDR1's 17 characters. On a protected volume HDR1's accessibility
// character is 1 (TapeMount.Protected).
func (m *TapeMount) newHeaders(name string, v, sequence int, c TapeCreate) tapeHeaders {
	fileID, rest := ansilabel.SplitName(name)

	h1 := ansilabel.Header1{
		FileID: fileID, FileSet: m.fileSet(), Section: 1, Sequence: sequence,
		Created: c.Today, Expires: c.Today, System: systemCode,
	}
	h1.SetVersion(v)

	if m.Protected {
		h1.Accessibility = ansilabel.ProtectedAccessibility
	}

	var fat [ansilabel.AttributesSize]byte

	if a := c.Attributes; a != nil {
		if c.RecordAttributes {
			copy(fat[:], a.RecordAttributes[:])
		}

		if c.Expiration {
			h1.Expires = ansilabel.Date{}
			if a.Expires != 0 {
				h1.Expires = ansilabel.DateOf(vmsdef.GoTime(a.Expires))
			}
		}
	}

	if !c.RecordAttributes {
		fat[0], fat[1] = fatFixed, fatCR
		binary.LittleEndian.PutUint16(fat[2:], uint16(c.blockSizeFor(*m)))
	}

	h := tapeHeaders{h1: h1, h2: header2For(fat, c.blockSizeFor(*m), c.PrintControlKept)}

	if !m.NoHDR3 {
		h.h3 = &ansilabel.Header3{Attributes: fat}
		h.h4 = &ansilabel.Header4{NameRest: rest}
	}

	return h
}

// tapeAttributesFit reports whether a file of record attributes fat
// fits blocks of blockSize bytes: its record size (FAT$W_RSIZE, the
// longest record or a fixed record's size) and its largest record
// (FAT$W_MAXREC, RMS's MRS) at most the largest record the blocks take
// (TapeStream's MaxRecord; VMS 7.1 refused MRS 3000 in blocks of 2048,
// testdata/rms200's R02), and for undefined records its largest record
// at most a block. VMS 7.1's ACP
// refused a create of a variable-length file whose longest record and
// its count passed the block, SS$_BADATTRIB (testdata/rms200's C01:
// 2045 bytes in blocks of 2048; B01: 2044 in blocks of 512), and took
// one that filled it (C01: 2044 in 2048). The other formats' limits
// are the same rule's, unconfirmed.
func tapeAttributesFit(fat [ansilabel.AttributesSize]byte, blockSize int) bool {
	rsize := int(binary.LittleEndian.Uint16(fat[2:]))

	switch fat[0] & 0x0F {
	case fatUndefined:
		return int(binary.LittleEndian.Uint16(fat[16:])) <= blockSize
	case fatFixed:
		return rsize <= blockSize
	}

	st := TapeStream{format: ondisk.RecordFormat(fat[0] & 0x0F), blockSize: blockSize}
	mrs := int(binary.LittleEndian.Uint16(fat[16:]))

	return rsize <= st.MaxRecord() && mrs <= st.MaxRecord()
}

// The record formats and attributes of $FATDEF that HDR2 tells.
const (
	fatUndefined = 0
	fatFixed     = 1
	fatVariable  = 2
	fatVFC       = 3
	fatFortran   = 1 // FAT$V_FORTRANCC
	fatCR        = 2 // FAT$V_IMPLIEDCC
	fatPrint     = 4 // FAT$V_PRINTCC
)

// header2For is HDR2 for a file whose record attributes are fat,
// written in blocks of blockSize bytes, as testdata/tp197's files.tap
// shows VMS 7.1 wrote it: fixed records F, their size the record
// length; variable (and stream) records D, the record length the
// largest record and its 4-byte count (the block size for a record size
// of 0); undefined U, the record length the largest record's size
// (FAT$W_MAXREC: files.tap's 512), or the block size for none, as VMS
// 7.1 wrote testdata/ans199's D.DAT; the form control A for FORTRAN
// carriage control, a space for carriage return, M for none.
func header2For(fat [ansilabel.AttributesSize]byte, blockSize uint32, printKept bool) *ansilabel.Header2 {
	rsize := int(binary.LittleEndian.Uint16(fat[2:]))

	h2 := &ansilabel.Header2{BlockLength: int(blockSize), FormControl: ansilabel.FormControlNone}

	switch fat[0] & 0x0F {
	case fatFixed:
		h2.RecordFormat, h2.RecordLength = ansilabel.FormatFixed, rsize
	case fatUndefined:
		h2.RecordFormat, h2.RecordLength = ansilabel.FormatUndefined, int(blockSize)
		if maxrec := int(binary.LittleEndian.Uint16(fat[16:])); maxrec > 0 {
			h2.RecordLength = maxrec
		}
	default:
		// A D record's length: the longest record, its fixed control,
		// and its count, or the block for a file with no longest record
		// (VMS 7.1: V.TXT's 132 gave 136, VFC.TXT's 44 and 2 of control
		// 50, S.TXT's 18 22, T.TXT's 0 2048; testdata/rms200's
		// scratch.tap).
		h2.RecordFormat, h2.RecordLength = ansilabel.FormatVariable, int(blockSize)
		if rsize > 0 {
			control := 0
			if fat[0]&0x0F == fatVFC {
				control = int(fat[15])
			}

			h2.RecordLength = rsize + control + tapeCountSize
		}
	}

	// Print-file carriage control is carriage return's ' ' (VMS 7.1's
	// VFC.TXT), unless the records are said to keep it (PrintControlKept).
	switch {
	case fat[1]&fatFortran != 0:
		h2.FormControl = ansilabel.FormControlFortran
	case fat[1]&fatCR != 0, fat[1]&fatPrint != 0 && !printKept:
		h2.FormControl = ansilabel.FormControlCR
	}

	return h2
}

// writeTapeLabels writes labels at u's position.
func writeTapeLabels(u *TapeUnit, labels []ansilabel.Label) error {
	for _, l := range labels {
		if r, err := u.Write(l.Format()); err != nil || r.Outcome != TapeOK {
			return tapeFailure(r, err)
		}
	}

	return nil
}

// writeTapeMark writes a tape mark at u's position.
func writeTapeMark(u *TapeUnit) error {
	if r, err := u.WriteTapeMark(); err != nil || r.Outcome != TapeOK {
		return tapeFailure(r, err)
	}

	return nil
}

// unit is f's drive, if f is still its volume's file accessed.
func (f *TapeFile) unit() (*TapeUnit, *tapeACP, error) {
	_, acp, u, err := f.table.labeledMount(f.key)
	if err != nil {
		return nil, nil, err
	}

	if acp.open != f {
		return nil, nil, ErrACPNotMounted
	}

	return u, acp, nil
}

// Read reads f's next block, as the drive reads one (TapeUnit.Read): at
// the tape mark after the data, ErrACPEndOfFile, and again after it. A
// file written and not yet given its trailers can't be read
// (ErrTapeFileWriting): "the magtape ACP does not allow the reading of a
// file that has been written until one of three events occurs: the file
// is deaccessed, rewound, or backspaced" (the I/O manual).
func (f *TapeFile) Read(size int) (TapeResult, error) {
	u, acp, err := f.unit()
	if err != nil {
		return TapeResult{}, err
	}

	if !f.trailed {
		return TapeResult{}, ErrTapeFileWriting
	}

	if acp.pending != nil {
		return TapeResult{}, acp.pending.needed()
	}

	if f.atEnd {
		return TapeResult{}, ErrACPEndOfFile
	}

	r, err := u.Read(false, size)
	if err != nil {
		return r, err
	}

	switch r.Outcome {
	case TapeMark:
		// EOV1 after the mark: the file goes on on the set's next
		// volume (tapeset.go), the next block read there.
		ended, err := sectionEnded(u)
		if err != nil {
			return TapeResult{}, err
		}

		if ended {
			return TapeResult{}, f.leaveSection(u, acp)
		}

		f.atEnd = true

		return TapeResult{}, ErrACPEndOfFile
	case TapeOK, TapeOverrun, TapeDataError:
		f.blocks++
	}

	return r, nil
}

// Write writes data as f's next block (TapeUnit.Write). A file open for
// reading can't be written (ErrACPReadOnly).
//
// A write that leaves the tape at or past the end-of-tape marker ends
// the volume (endVolume, tapeset.go), the block kept; the file's next
// write, until the next volume is mounted, is a *TapeVolumeNeeded.
func (f *TapeFile) Write(data []byte) (TapeResult, error) {
	u, acp, err := f.unit()
	if err != nil {
		return TapeResult{}, err
	}

	if !f.write {
		return TapeResult{}, ErrACPReadOnly
	}

	if acp.pending != nil {
		return TapeResult{}, acp.pending.needed()
	}

	r, err := u.Write(data)
	if err == nil && r.Outcome == TapeOK {
		f.blocks++
		f.trailed, f.atEnd = false, false

		if u.State().EOT {
			m, _, _, merr := f.table.labeledMount(f.key)
			if merr != nil {
				return r, merr
			}

			if err := f.endVolume(u, acp, m); err != nil {
				return r, err
			}
		}
	}

	return r, err
}

// Deaccess closes f. A file written gets its trailer labels
// (writeTrailers), the tape left between the two tape marks that end
// the volume, the next file's place. A file read, or opened for writing
// and not written, leaves the tape where it is, the next file the
// current position's.
func (f *TapeFile) Deaccess() error {
	u, acp, err := f.unit()
	if err != nil {
		return err
	}

	// A volume ended at the end of the tape: the file goes on, if only
	// with its trailers, on the next (tapeset.go).
	if acp.pending != nil {
		return acp.pending.needed()
	}

	acp.open = nil
	acp.at(f.info.Index + 1)

	if f.trailed {
		return nil
	}

	if err := f.writeTrailers(u); err != nil {
		return err
	}

	if r, err := u.SkipRecords(-1); err != nil || r.Outcome != TapeMark {
		return tapeFailure(r, err)
	}

	return nil
}

// writeTrailers writes f's trailer labels where the tape is, the end of
// its data: a tape mark, EOF1 (with the blocks before the position) and
// the trailers its headers have, and the two tape marks that end the
// volume, the tape left after them.
func (f *TapeFile) writeTrailers(u *TapeUnit) error {
	trailers := f.hdrs.trailers(ansilabel.KindEOF, f.blocks)

	steps := []func() error{
		func() error { return writeTapeMark(u) },
		func() error { return writeTapeLabels(u, trailers) },
		func() error { return writeTapeMark(u) },
		func() error { return writeTapeMark(u) },
	}

	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}

	f.trailed = true

	return nil
}

// Attributes are f's attributes as IO$_ACCESS reads them: its name, its
// record attributes (HDR3's, or made from HDR2 without one), and its
// creation and expiration dates.
func (f *TapeFile) Attributes() ACPAttributes { return tapeAttributes(f.hdrs) }

// TapeACPAttributes are the attributes of the file info names, which
// TapeACPLookup has just found.
func (t *MountTable) TapeACPAttributes(device string, info TapeFileInfo) (ACPAttributes, error) {
	_, _, u, err := t.readyMount(device)
	if err != nil {
		return ACPAttributes{}, err
	}

	if err := seekFile(u, info.Index); err != nil {
		return ACPAttributes{}, err
	}

	h, end, err := readHeaders(u)
	if err != nil {
		return ACPAttributes{}, err
	}

	if end {
		return ACPAttributes{}, ErrACPNoSuchFile
	}

	return tapeAttributes(h), nil
}

// fatNoSpan is FAT$M_NOSPAN, which VMS 7.1's ACP adds to every tape
// file's record attributes when it gives them (testdata/ans199's A04,
// F01), though HDR3 keeps the attributes as they were given.
const fatNoSpan = 0x08

// tapeAttributes are the attributes a file's header labels h give: its
// name, its record attributes (HDR3's, or made from HDR2 without one),
// FAT$M_NOSPAN added, HDR2's block length, HDR1's accessibility, and
// its creation and expiration dates.
func tapeAttributes(h tapeHeaders) ACPAttributes {
	a := ACPAttributes{Name: ansilabel.SpecOf(h.name(), h.h1.Version()), Accessibility: ' '}

	if h.h3 != nil {
		copy(a.RecordAttributes[:], h.h3.Attributes[:])
	} else if h.h2 != nil {
		a.RecordAttributes = attributesFromHeader2(*h.h2)
	}

	a.RecordAttributes[1] |= fatNoSpan

	if h.h2 != nil {
		a.BlockSize = uint16(h.h2.BlockLength)
	}

	if acc := h.h1.Accessibility; acc != 0 {
		a.Accessibility = acc
	}

	if !h.h1.Created.IsZero() {
		a.Created = vmsdef.Time(h.h1.Created.Time(time.Local))
	}

	if !h.h1.Expires.IsZero() {
		a.Expires = vmsdef.Time(h.h1.Expires.Time(time.Local))
	}

	return a
}

// attributesFromHeader2 are the record attributes HDR2 alone says, as
// VMS 7.1 gave them for a file of a mount /NOHDR3 (testdata/ans199's
// A10): its format, its form control, and its record length, less a
// variable record's count, as the record size and the largest record's.
func attributesFromHeader2(h2 ansilabel.Header2) (fat [32]byte) {
	size := h2.RecordLength

	switch h2.RecordFormat {
	case ansilabel.FormatFixed:
		fat[0] = fatFixed
	case ansilabel.FormatVariable:
		fat[0] = fatVariable
		size = max(size-4, 0)
	default:
		fat[0], size = fatUndefined, 0
	}

	switch h2.FormControl {
	case ansilabel.FormControlFortran:
		fat[1] = fatFortran
	case ansilabel.FormControlCR:
		fat[1] = fatCR
	}

	binary.LittleEndian.PutUint16(fat[2:], uint16(size))
	binary.LittleEndian.PutUint16(fat[16:], uint16(size))

	return fat
}
