package rms

import (
	"github.com/tucats/govax/internal/tapeimage"
)

// The tape unit (docs/planning/PHASE-198 - magtape driver.md, Decision 1).
//
// # What a tape drive remembers
//
// A disk drive is little more than the pack in it: any block can be read
// at any time. A tape drive is a machine with a state. The tape is at
// some position, and every operation starts there and leaves it
// somewhere else; the drive also remembers what the last operation ran
// into (a tape mark, the end-of-tape marker, the beginning of the tape),
// whether it still knows where the tape is at all, and whether the
// operating system has acknowledged the reel now in it ("volume valid").
// VMS shows that state to programs as a tape's device-dependent
// characteristics, DEVDEPEND, which every $QIO's I/O status block
// carries: the $MTDEF bits MT$M_BOT, EOF, EOT, LOST, and HWL, and the
// density.
//
// A TapeUnit is that machine for one tape drive. It is rms's (Phase 197,
// Decision 7), beside the reel it reads and writes, so that the reel has
// one owner and one position whoever moves it: the magtape driver
// (internal/corevms's tapedriver.go) for a program's $QIO, and later the
// tape ACP and BACKUP. A unit is made the first time something asks for
// it (MountTable.TapeUnit) and lasts as long as the system, through
// every reel loaded in its drive: the reel is whatever is attached to
// the drive when an operation starts.
//
// The unit speaks in its own terms (TapeOutcome); turning them into VMS
// statuses (SS$_ENDOFFILE, SS$_DATAOVERUN, ...) is the driver's work.
// Which outcome VMS's TU81 on simh's TQ gives for which tape is settled
// by the probe testdata/drv198; where the I/O manual doesn't say, the
// choices here are the phase doc's Decision 3, unconfirmed until then.

// TapeOutcome is how a tape operation ended.
type TapeOutcome int

const (
	// TapeOK: the operation did what it was asked.
	TapeOK TapeOutcome = iota

	// TapeMark: a read or a skip met a tape mark. Forward, the tape is
	// past it; in reverse, before it.
	TapeMark

	// TapeBOT: an operation in reverse reached the beginning of the
	// tape without what it was looking for.
	TapeBOT

	// TapeEndOfVolume: a forward skip met two tape marks in a row (the
	// logical end of the volume) and stopped between them, or started
	// there and didn't move.
	TapeEndOfVolume

	// TapeEOT: a forward skip over records stopped at the end-of-tape
	// marker (the reel's capacity).
	TapeEOT

	// TapeOverrun: the record read was larger than the buffer. Data
	// holds the whole record; Length is its size.
	TapeOverrun

	// TapeDataError: the read met something it couldn't read: a record
	// recorded with an error (its data is in Data), a malformed object,
	// or the end of the data on the reel. The drive no longer knows where
	// the tape is (LOST).
	TapeDataError

	// TapeFormatError: a record larger than the drive can read (more than
	// MaxTapeRead bytes). The drive loses its position, as for a data
	// error.
	TapeFormatError

	// TapePositionLost: refused, because the drive doesn't know where the
	// tape is; only a rewind (or an unload) brings it back.
	TapePositionLost

	// TapeWriteLocked: refused, because the reel is write-locked (loaded
	// without its write ring).
	TapeWriteLocked

	// TapeNoReel: refused, because the drive is empty.
	TapeNoReel

	// TapeNotValid: refused, because no reel in the drive has been
	// acknowledged (PackAck) since it was loaded.
	TapeNotValid
)

// tapeOutcomeNames are the outcomes' names, for String.
var tapeOutcomeNames = [...]string{
	TapeOK:           "OK",
	TapeMark:         "tape mark",
	TapeBOT:          "beginning of tape",
	TapeEndOfVolume:  "logical end of volume",
	TapeEOT:          "end of tape",
	TapeOverrun:      "data overrun",
	TapeDataError:    "data error",
	TapeFormatError:  "format error",
	TapePositionLost: "position lost",
	TapeWriteLocked:  "write locked",
	TapeNoReel:       "no reel",
	TapeNotValid:     "volume not valid",
}

// String names o.
func (o TapeOutcome) String() string {
	if o >= 0 && int(o) < len(tapeOutcomeNames) {
		return tapeOutcomeNames[o]
	}

	return "unknown outcome"
}

// MinTapeBlock is the smallest block a tape driver reads or writes: 14
// bytes (the I/O User's Reference Manual, 3.3). A shorter record on a
// reel is a "noise block", which reads pass over as if it weren't there.
const MinTapeBlock = 14

// MaxTapeRead is the largest record simh's TQ reads: 65,536 bytes
// (TAPE-FORMAT.md §9). A longer one is a format error.
const MaxTapeRead = 65536

// TapeResult is what one tape operation did.
type TapeResult struct {
	// Outcome is how it ended.
	Outcome TapeOutcome

	// Count is what it moved: a read's or write's bytes (for an overrun,
	// the record's whole size), or a skip's records or files.
	Count int

	// Data is a read's record, whole and in the order it is on the tape,
	// whichever way it was read: the driver copies what fits.
	Data []byte
}

// TapeDensity is the density of a TU81 on simh's TQ as VMS 7.1 showed
// it (testdata/tp197): the drive's own, PE 1600 bits per inch, before it
// has acknowledged a reel and after a reel is unloaded; and, once a reel
// is acknowledged, GCR 6250, whatever the reel holds (a blank one, a
// hand-written one). The values are $MTDEF's MT$K_ codes, which the
// driver puts in DEVDEPEND's density field. (Why VMS showed 6250 for
// every reel is unconfirmed: the TQ's answer to the drive's "online"
// presumably names it.)
const (
	TapeDensityDrive = 4 // MT$K_PE_1600
	TapeDensityReel  = 5 // MT$K_GCR_6250
)

// TapeState is a unit's state, as DEVDEPEND and the device's status
// show it.
type TapeState struct {
	// Loaded says a reel is in the drive; WriteLocked that it has no
	// write ring.
	Loaded, WriteLocked bool

	// Valid says the reel has been acknowledged (PackAck) since it was
	// loaded: volume valid.
	Valid bool

	// Used says the drive has acknowledged a reel since the system
	// started: VMS 7.1's DEVDEPEND and DEVSTS kept bits from then on,
	// whose names the manual doesn't give (testdata/tp197).
	Used bool

	// Density is the density's MT$K_ code.
	Density uint32

	// BOT says the tape is at the beginning of the tape; EOT that it is
	// at or past the end-of-tape marker; EOF that the last operation to
	// move it met a tape mark; Lost that the drive doesn't know where the
	// tape is.
	BOT, EOT, EOF, Lost bool
}

// TapeUnit is one tape drive's state (this file's comment).
type TapeUnit struct {
	table  *MountTable
	device string

	valid, used bool
	density     uint32
	eof, lost   bool
}

// TapeUnit is device's tape unit, made the first time it is asked for.
// device is a tape drive's name (MUA0:, _MUA0, ...); whether the system
// has such a drive is the caller's to know.
func (t *MountTable) TapeUnit(device string) *TapeUnit {
	key := normalizeDeviceName(device)

	if u, ok := t.tapeUnits[key]; ok {
		return u
	}

	if t.tapeUnits == nil {
		t.tapeUnits = map[string]*TapeUnit{}
	}

	u := &TapeUnit{table: t, device: key, density: TapeDensityDrive}
	t.tapeUnits[key] = u

	return u
}

// reel is the tape in the unit's drive, if there is one.
func (u *TapeUnit) reel() (*tapeimage.Tape, bool) {
	return u.table.Tape(u.device)
}

// State is the unit's state now.
func (u *TapeUnit) State() TapeState {
	s := TapeState{Valid: u.valid, Used: u.used, Density: u.density, EOF: u.eof, Lost: u.lost}

	if tape, ok := u.reel(); ok {
		s.Loaded = true
		s.WriteLocked = tape.WriteLocked()
		s.BOT = tape.AtBOT() && !u.lost
		s.EOT = tape.EOT()
	}

	return s
}

// Position is the reel's position, a byte offset (0 for none).
func (u *TapeUnit) Position() int64 {
	if tape, ok := u.reel(); ok {
		return tape.Position()
	}

	return 0
}

// ready is the check every operation that needs an acknowledged reel
// makes first: the reel, or the outcome that refuses the operation.
func (u *TapeUnit) ready() (*tapeimage.Tape, TapeOutcome) {
	tape, ok := u.reel()

	switch {
	case !ok:
		return nil, TapeNoReel
	case !u.valid:
		return nil, TapeNotValid
	}

	return tape, TapeOK
}

// moving is the check an operation that moves the tape from where it is
// makes: ready's, and the position known.
func (u *TapeUnit) moving() (*tapeimage.Tape, TapeOutcome) {
	tape, outcome := u.ready()
	if outcome == TapeOK && u.lost {
		return nil, TapePositionLost
	}

	return tape, outcome
}

// PackAck acknowledges the reel in the drive, making the volume valid:
// what IO$_PACKACK does, and what MOUNT and INITIALIZE do first. The
// reel stays where it is. An empty drive is TapeNoReel.
func (u *TapeUnit) PackAck() TapeResult {
	if _, ok := u.reel(); !ok {
		return TapeResult{Outcome: TapeNoReel}
	}

	u.valid, u.used = true, true
	u.density = TapeDensityReel

	return TapeResult{}
}

// Available ends the volume's validity and rewinds the reel, leaving it
// in the drive: IO$_AVAILABLE.
func (u *TapeUnit) Available() TapeResult {
	tape, ok := u.reel()
	if !ok {
		return TapeResult{Outcome: TapeNoReel}
	}

	tape.Rewind()
	u.valid, u.eof, u.lost = false, false, false

	return TapeResult{}
}

// Rewind moves the reel to the beginning of the tape, which also finds
// a lost position again: IO$_REWIND.
func (u *TapeUnit) Rewind() TapeResult {
	tape, outcome := u.ready()
	if outcome != TapeOK {
		return TapeResult{Outcome: outcome}
	}

	tape.Rewind()
	u.eof, u.lost = false, false

	return TapeResult{}
}

// Unload rewinds the reel and takes it out of the drive (IO$_UNLOAD,
// IO$_REWINDOFF, and DISMOUNT's unload), which detaches it, as simh's TQ
// did (testdata/tp197's U01; the phase doc's Decision 5): the drive is
// empty afterwards, its density the drive's own again. err is a host
// failure closing the reel's file, which is detached anyway.
func (u *TapeUnit) Unload() (TapeResult, error) {
	tape, outcome := u.ready()
	if outcome != TapeOK {
		return TapeResult{Outcome: outcome}, nil
	}

	tape.Rewind()
	u.valid, u.eof, u.lost = false, false, false
	u.density = TapeDensityDrive

	return TapeResult{}, u.table.detachReel(u.device)
}

// detachReel takes the reel out of device's drive whatever is mounted
// there, as an unload does: a reel's foreign mount can't stop the tape
// from leaving its drive. err is a host failure closing the file.
func (t *MountTable) detachReel(device string) error {
	a, ok := t.attached[device]
	if !ok || a.tape == nil {
		return nil
	}

	t.removeAttachment(device, a)

	return a.file.Close()
}

// Read reads the next record, forward or (reverse) backward, for a
// buffer of size bytes (65,535 at most from a $QIO). Records shorter than
// MinTapeBlock are passed over, as VMS's driver ignores noise blocks.
//
// The outcomes: TapeOK with the record; TapeOverrun with the record
// when it's larger than size; TapeMark (the tape past the mark forward,
// before it in reverse); TapeBOT in reverse at the beginning of the
// tape; TapeDataError, the position lost, for a record recorded with an
// error (its data in Data), a malformed object, or the end of the data;
// TapeFormatError, the position lost, for a record over MaxTapeRead
// bytes; and ready's and moving's refusals. err is a host failure,
// which loses the position too.
func (u *TapeUnit) Read(reverse bool, size int) (TapeResult, error) {
	tape, outcome := u.moving()
	if outcome != TapeOK {
		return TapeResult{Outcome: outcome}, nil
	}

	u.eof = false

	for {
		var (
			data []byte
			st   tapeimage.Status
			err  error
		)

		if reverse {
			data, st, err = tape.ReadReverse()
		} else {
			data, st, err = tape.ReadForward()
		}

		if err != nil {
			u.lost = true

			return TapeResult{Outcome: TapeDataError}, err
		}

		switch st {
		case tapeimage.StatusOK, tapeimage.StatusDataError:
			if len(data) < MinTapeBlock {
				continue // a noise block
			}

			return u.delivered(data, st == tapeimage.StatusDataError, size), nil

		case tapeimage.StatusTapeMark:
			u.eof = true

			return TapeResult{Outcome: TapeMark}, nil

		case tapeimage.StatusBOT:
			return TapeResult{Outcome: TapeBOT}, nil
		}

		// The end of the data, or a malformed object.
		u.lost = true

		return TapeResult{Outcome: TapeDataError}, nil
	}
}

// delivered is the result of reading a record, data, into a buffer of
// size bytes; flagged says it was recorded with an error.
func (u *TapeUnit) delivered(data []byte, flagged bool, size int) TapeResult {
	r := TapeResult{Outcome: TapeOK, Count: len(data), Data: data}

	switch {
	case len(data) > MaxTapeRead:
		u.lost = true
		r = TapeResult{Outcome: TapeFormatError}
	case flagged:
		u.lost = true
		r.Outcome = TapeDataError
	case len(data) > size:
		r.Outcome = TapeOverrun
	}

	return r
}

// Write writes data as one record at the position: TapeOK, the count
// its size, or TapeWriteLocked and ready's and moving's refusals. Its
// size is the driver's to check (MinTapeBlock to 65,535 bytes). Whatever
// was on the reel after it is gone as far as any read can tell
// (tapeimage's tail). Whether the tape is at EOT afterwards is the
// state's.
func (u *TapeUnit) Write(data []byte) (TapeResult, error) {
	tape, outcome := u.moving()
	if outcome != TapeOK {
		return TapeResult{Outcome: outcome}, nil
	}

	st, err := tape.WriteRecord(data, false)

	return u.written(st, err, len(data))
}

// WriteTapeMark writes a tape mark at the position (IO$_WRITEOF), with
// Write's outcomes.
func (u *TapeUnit) WriteTapeMark() (TapeResult, error) {
	tape, outcome := u.moving()
	if outcome != TapeOK {
		return TapeResult{Outcome: outcome}, nil
	}

	st, err := tape.WriteTapeMark()

	return u.written(st, err, 0)
}

// written is the result of a write of n bytes whose tapeimage status is
// st.
func (u *TapeUnit) written(st tapeimage.Status, err error, n int) (TapeResult, error) {
	switch {
	case err != nil:
		u.lost = true

		return TapeResult{Outcome: TapeDataError}, err
	case st == tapeimage.StatusWriteLocked:
		return TapeResult{Outcome: TapeWriteLocked}, nil
	}

	u.eof = false

	return TapeResult{Count: n}, nil
}

// Erase erases the reel from the position to its end and rewinds it, as
// simh's TQ carries out TMSCP's erase (TAPE-FORMAT.md §9): an
// end-of-medium marker at the position, the rest of the file left as it
// is but past the end of the data. IO$_DSE and IO$M_ERASE do this.
// Erasing a lost position is refused (unconfirmed).
func (u *TapeUnit) Erase() (TapeResult, error) {
	tape, outcome := u.moving()
	if outcome != TapeOK {
		return TapeResult{Outcome: outcome}, nil
	}

	st, err := tape.WriteEOM()
	if r, err := u.written(st, err, 0); err != nil || r.Outcome != TapeOK {
		return r, err
	}

	tape.Rewind()

	return TapeResult{}, nil
}

// SkipRecords skips n records, forward for a positive n and in reverse
// for a negative one, counting the records it passes over (noise blocks
// among them) in the result. A forward skip that starts between two tape
// marks doesn't move (TapeEndOfVolume, 0). One that meets a tape mark
// stops past it (in reverse, before it) with TapeMark, the mark counted
// as one more, as the I/O manual has it ("plus 1"); one that reaches the
// end-of-tape marker going forward stops there (TapeEOT); one that
// reaches BOT in reverse stops there (TapeBOT); one that runs off the
// end of the data loses the position (TapeDataError).
func (u *TapeUnit) SkipRecords(n int) (TapeResult, error) {
	tape, outcome := u.moving()
	if outcome != TapeOK {
		return TapeResult{Outcome: outcome}, nil
	}

	u.eof = false

	if n > 0 {
		between, err := tape.BetweenTapeMarks()
		if err != nil {
			u.lost = true

			return TapeResult{Outcome: TapeDataError}, err
		}

		if between {
			return TapeResult{Outcome: TapeEndOfVolume}, nil
		}
	}

	forward := n > 0
	if n < 0 {
		n = -n
	}

	count := 0

	for count < n {
		if forward && tape.EOT() {
			return TapeResult{Outcome: TapeEOT, Count: count}, nil
		}

		_, st, err := tape.SpaceRecord(forward)
		if err != nil {
			u.lost = true

			return TapeResult{Outcome: TapeDataError, Count: count}, err
		}

		switch st {
		case tapeimage.StatusOK:
			count++

			continue

		case tapeimage.StatusTapeMark:
			u.eof = true

			return TapeResult{Outcome: TapeMark, Count: count + 1}, nil

		case tapeimage.StatusBOT:
			return TapeResult{Outcome: TapeBOT, Count: count}, nil
		}

		u.lost = true

		return TapeResult{Outcome: TapeDataError, Count: count}, nil
	}

	return TapeResult{Count: count}, nil
}

// SkipFiles skips n files, forward for a positive n and in reverse for a
// negative one: over records to and past a tape mark, n times, counting
// the tape marks passed. Forward, two tape marks in a row are the
// logical end of the volume: the skip stops between them
// (TapeEndOfVolume, the files before the second counted), and one that
// starts between them doesn't move; the end-of-tape marker doesn't stop
// it; running off the end of the data loses the position
// (TapeDataError). In reverse it stops before the n-th tape mark, or at
// BOT (TapeBOT), which the I/O manual counts as a file ("only tape marks
// ... and the BOT marker (when the tape moves in reverse) are counted";
// unconfirmed).
func (u *TapeUnit) SkipFiles(n int) (TapeResult, error) {
	tape, outcome := u.moving()
	if outcome != TapeOK {
		return TapeResult{Outcome: outcome}, nil
	}

	u.eof = false

	count, st, err := tape.SpaceFiles(n, n > 0)
	if err != nil {
		u.lost = true

		return TapeResult{Outcome: TapeDataError, Count: count}, err
	}

	if count > 0 {
		u.eof = true
	}

	switch st {
	case tapeimage.StatusOK:
		return TapeResult{Count: count}, nil
	case tapeimage.StatusLEOT:
		u.eof = true

		return TapeResult{Outcome: TapeEndOfVolume, Count: count}, nil
	case tapeimage.StatusBOT:
		return TapeResult{Outcome: TapeBOT, Count: count + 1}, nil
	}

	u.lost = true

	return TapeResult{Outcome: TapeDataError, Count: count}, nil
}

// SetDensity sets the density for the reel's next writes to code (an
// MT$K_ code), which a drive takes only at the beginning of the tape (the
// I/O manual, Table 3.5); elsewhere it is ignored (unconfirmed). MT$K_
// DEFAULT (0) is the drive's own.
func (u *TapeUnit) SetDensity(code uint32) {
	tape, ok := u.reel()
	if !ok || !tape.AtBOT() {
		return
	}

	if code == 0 {
		code = TapeDensityReel
	}

	u.density = code
}
