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
// Which outcome VMS's TU81 on simh's TQ gives for which tape was settled
// by the probe testdata/drv198; where neither the I/O manual nor the
// probe says, the choices here are the phase doc's Decision 3,
// unconfirmed.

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

	// TapeEOT: a write that would pass the reel's physical end, past
	// its end-of-tape marker (tapeimage's PhysicalEnd), wasn't made.
	// Skips never give it: VMS 7.1's went past the marker
	// (testdata/drv198's E02).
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
	// error, but the tape stays where it was, before the record; Count
	// is the record's size.
	TapeFormatError

	// TapePositionLost: refused, because the drive doesn't know where the
	// tape is. No operation of a unit gives it now: VMS's TU81 went on
	// reading, skipping, and writing from wherever the tape was
	// (testdata/drv198's L01 and R01), the position still lost until a
	// rewind.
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
// bytes (the I/O User's Reference Manual, 3.3), the smallest buffer a
// read takes. A shorter record on a reel, which the manual calls a
// "noise block", is read as any other record is: VMS 7.1's TU81 on
// simh's TQ delivered records of 8 bytes and of 1 (testdata/drv198's
// O01).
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

// TapeDensity is the density VMS 7.1 showed for a TU81 on simh's TQ
// (testdata/drv198's density rule): whatever the drive last reported,
// which depends on what was asked of it, not on the reel. It is PE 1600
// bits per inch (TapeDensitySensed) on an untouched drive and after
// every successful sense of the drive's characteristics; and GCR 6250
// (TapeDensitySet) after a set of them, whatever density the set asked
// for, after MOUNT, and after the first record read or written at BOT
// once a reel has become valid. Nothing else changes it: not reads,
// skips, or writes elsewhere, not an unload. The values are $MTDEF's
// MT$K_ codes, which the driver puts in DEVDEPEND's density field.
const (
	TapeDensitySensed = 4 // MT$K_PE_1600
	TapeDensitySet    = 5 // MT$K_GCR_6250
)

// TapeState is a unit's state, as DEVDEPEND and the device's status
// show it.
type TapeState struct {
	// Loaded says a reel is in the drive; WriteLocked that it has no
	// write ring.
	Loaded, WriteLocked bool

	// Valid says the reel has been acknowledged (PackAck) since it was
	// loaded and not made available since: volume valid.
	Valid bool

	// Acknowledged says the reel in the drive has been acknowledged since
	// it was loaded, whatever has happened since: an AVAILABLE ends the
	// volume's validity but not this (DEVSTS's %X20 in testdata/drv198's
	// V02).
	Acknowledged bool

	// Used says the drive has acknowledged a reel since the system
	// started: VMS 7.1's DEVDEPEND and DEVSTS kept bits from then on,
	// whose names the manual doesn't give (testdata/tp197).
	Used bool

	// Density is the density's MT$K_ code.
	Density uint32

	// BOT says the drive reports the tape at the beginning of the tape
	// (TapeUnit's bot); EOT that it is at or past the end-of-tape marker;
	// EOF that the last operation to move it met a tape mark; Lost that
	// the drive doesn't know where the tape is.
	BOT, EOT, EOF, Lost bool
}

// TapeUnit is one tape drive's state (this file's comment).
type TapeUnit struct {
	table  *MountTable
	device string

	// valid, used, and acked are TapeState's Valid, Used, and
	// Acknowledged.
	valid, used, acked bool

	// density is the density's MT$K_ code (TapeDensitySensed and
	// TapeDensitySet); fresh says the reel has become valid since the
	// last record read or written at BOT, the next of which sets the
	// density to TapeDensitySet.
	density uint32
	fresh   bool

	// eof and lost are TapeState's EOF and Lost.
	eof, lost bool

	// bot says the drive reports the tape at BOT. VMS 7.1 showed BOT
	// only once an operation had met it (a rewind, an AVAILABLE, a
	// PACKACK, an operation in reverse that ran into it), not after a
	// reverse read that left the tape there (testdata/drv198's Q01), nor
	// after an erase, which rewinds (Z01), nor after a physical transfer
	// the drive refused (X01). The tape itself being at BOT is the
	// reel's AtBOT.
	bot bool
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

	u := &TapeUnit{table: t, device: key, density: TapeDensitySensed}
	t.tapeUnits[key] = u

	return u
}

// reel is the tape in the unit's drive, if there is one.
func (u *TapeUnit) reel() (*tapeimage.Tape, bool) {
	return u.table.Tape(u.device)
}

// State is the unit's state now.
func (u *TapeUnit) State() TapeState {
	s := TapeState{Valid: u.valid, Used: u.used, Acknowledged: u.acked, Density: u.density, EOF: u.eof, Lost: u.lost}

	if tape, ok := u.reel(); ok {
		s.Loaded = true
		s.WriteLocked = tape.WriteLocked()
		s.BOT = u.bot && tape.AtBOT() && !u.lost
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

// moving is the check an operation that moves the tape makes: ready's.
// The operation no longer reports BOT, nor a tape mark met before it.
func (u *TapeUnit) moving() (*tapeimage.Tape, TapeOutcome) {
	tape, outcome := u.ready()
	if outcome == TapeOK {
		u.bot, u.eof = false, false
	}

	return tape, outcome
}

// PackAck acknowledges the reel in the drive, making the volume valid:
// what IO$_PACKACK does, and what MOUNT and INITIALIZE do first. The
// reel stays where it is. An empty drive is TapeNoReel. A volume valid
// already is left as it is (testdata/drv198's X01); one made valid
// reports BOT if the tape is there, and its next record read or
// written at BOT sets the density (TapeDensity).
func (u *TapeUnit) PackAck() TapeResult {
	tape, ok := u.reel()
	if !ok {
		return TapeResult{Outcome: TapeNoReel}
	}

	if !u.valid {
		u.valid, u.fresh = true, true
		u.bot = tape.AtBOT()
	}

	u.used, u.acked = true, true

	return TapeResult{}
}

// labelRead is what MOUNT's read of the reel's first block leaves
// behind: the density set (TapeDensity), whatever the block was.
func (u *TapeUnit) labelRead() {
	u.density, u.fresh = TapeDensitySet, false
}

// HideBOT is a physical transfer the drive refused because the volume
// wasn't valid: the drive no longer reports BOT (testdata/drv198's V02
// and X01) until something meets it again.
func (u *TapeUnit) HideBOT() {
	u.bot = false
}

// Sensed is a successful sense of the drive's characteristics: the
// density reported as TapeDensitySensed (TapeDensity).
func (u *TapeUnit) Sensed() {
	u.density = TapeDensitySensed
}

// SetCharacteristics is a successful set of the drive's
// characteristics: the density reported as TapeDensitySet, whatever
// density the set asked for (TapeDensity).
func (u *TapeUnit) SetCharacteristics() {
	u.density = TapeDensitySet
}

// transferred is a record read or written successfully, which sets the
// density (TapeDensity) when it started at BOT on a fresh volume.
func (u *TapeUnit) transferred(atBOT bool) {
	if u.fresh && atBOT {
		u.density, u.fresh = TapeDensitySet, false
	}
}

// Available ends the volume's validity and rewinds the reel, leaving it
// in the drive: IO$_AVAILABLE.
func (u *TapeUnit) Available() TapeResult {
	tape, ok := u.reel()
	if !ok {
		return TapeResult{Outcome: TapeNoReel}
	}

	tape.Rewind()
	u.valid, u.eof, u.lost, u.bot = false, false, false, true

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
	u.eof, u.lost, u.bot = false, false, true

	return TapeResult{}
}

// Unload rewinds the reel and takes it out of the drive (IO$_UNLOAD,
// IO$_REWINDOFF, and DISMOUNT's unload), which detaches it, as simh's TQ
// did (testdata/tp197's U01; the phase doc's Decision 5): the drive is
// empty afterwards, its density what it was (testdata/drv198's T01).
// err is a host failure closing the reel's file, which is detached
// anyway.
func (u *TapeUnit) Unload() (TapeResult, error) {
	tape, outcome := u.ready()
	if outcome != TapeOK {
		return TapeResult{Outcome: outcome}, nil
	}

	tape.Rewind()
	u.valid, u.acked, u.fresh, u.eof, u.lost, u.bot = false, false, false, false, false, false

	return TapeResult{}, u.table.detachReel(u.device)
}

// detachReel takes the reel out of device's drive whatever is mounted
// there, as an unload does: a reel's foreign mount can't stop the tape
// from leaving its drive. A reel of a series is followed by the next,
// which its stepper loads (reelstep.go). err is a host failure closing
// the file.
func (t *MountTable) detachReel(device string) error {
	a, ok := t.attached[device]
	if !ok || a.tape == nil {
		return nil
	}

	t.removeAttachment(device, a)
	err := a.file.Close()

	t.stepReel(device, a)

	return err
}

// Read reads the next record, forward or (reverse) backward, for a
// buffer of size bytes (65,535 at most from a $QIO).
//
// The outcomes: TapeOK with the record; TapeOverrun with the record
// when it's larger than size; TapeMark (the tape past the mark forward,
// before it in reverse); TapeBOT in reverse at the beginning of the
// tape; TapeDataError, the position lost, for a record recorded with an
// error (its data in Data), a malformed object, or the end of the data;
// TapeFormatError, the position lost, for a record over MaxTapeRead
// bytes read forward, the tape left before it (testdata/drv198's Q01);
// and ready's refusals. err is a host failure, which loses the position
// too.
func (u *TapeUnit) Read(reverse bool, size int) (TapeResult, error) {
	tape, outcome := u.moving()
	if outcome != TapeOK {
		return TapeResult{Outcome: outcome}, nil
	}

	atBOT := tape.AtBOT()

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
		r := u.delivered(data, st == tapeimage.StatusDataError, size)

		switch r.Outcome {
		case TapeOK, TapeOverrun:
			u.transferred(atBOT && !reverse)
		case TapeFormatError:
			if !reverse {
				_, _, err = tape.SpaceRecord(false)
			}
		}

		return r, err

	case tapeimage.StatusTapeMark:
		u.eof = true

		return TapeResult{Outcome: TapeMark}, nil

	case tapeimage.StatusBOT:
		u.bot = true

		return TapeResult{Outcome: TapeBOT}, nil
	}

	// The end of the data, or a malformed object.
	u.lost = true

	return TapeResult{Outcome: TapeDataError}, nil
}

// delivered is the result of reading a record, data, into a buffer of
// size bytes; flagged says it was recorded with an error.
func (u *TapeUnit) delivered(data []byte, flagged bool, size int) TapeResult {
	r := TapeResult{Outcome: TapeOK, Count: len(data), Data: data}

	switch {
	case len(data) > MaxTapeRead:
		u.lost = true
		r = TapeResult{Outcome: TapeFormatError, Count: len(data)}
	case flagged:
		u.lost = true
		r.Outcome = TapeDataError
	case len(data) > size:
		r.Outcome = TapeOverrun
	}

	return r
}

// Write writes data as one record at the position: TapeOK, the count
// its size, or TapeWriteLocked and ready's refusals. Its size is the
// driver's to check (MinTapeBlock to 65,535 bytes). Whatever was on the
// reel after it is gone as far as any read can tell (tapeimage's tail).
// Whether the tape is at EOT afterwards is the state's.
func (u *TapeUnit) Write(data []byte) (TapeResult, error) {
	tape, outcome := u.moving()
	if outcome != TapeOK {
		return TapeResult{Outcome: outcome}, nil
	}

	atBOT := tape.AtBOT()

	st, err := tape.WriteRecord(data, false)

	r, err := u.written(st, err, len(data))
	if err == nil && r.Outcome == TapeOK {
		u.transferred(atBOT)
	}

	return r, err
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
	case st == tapeimage.StatusEOM:
		// The reel's physical end, past its EOT marker: nothing written.
		return TapeResult{Outcome: TapeEOT}, nil
	}

	return TapeResult{Count: n}, nil
}

// Erase erases the reel from the position to its end and rewinds it, as
// simh's TQ carries out TMSCP's erase (TAPE-FORMAT.md §9): an
// end-of-medium marker at the position, the rest of the file left as it
// is but past the end of the data. IO$_DSE and IO$M_ERASE do this. The
// drive doesn't report BOT afterwards (the unit's bot), as VMS 7.1's
// didn't (testdata/drv198's Z01).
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
// among them) in the result. One that meets a tape mark stops past it
// (in reverse, before it) with TapeMark, the mark counted as one more,
// as the I/O manual has it ("plus 1"), even the second of the two that
// end the volume (testdata/drv198's K01); the end-of-tape marker doesn't
// stop it (E02); one that reaches BOT in reverse stops there (TapeBOT);
// one that runs off the end of the data loses the position
// (TapeDataError).
func (u *TapeUnit) SkipRecords(n int) (TapeResult, error) {
	tape, outcome := u.moving()
	if outcome != TapeOK {
		return TapeResult{Outcome: outcome}, nil
	}

	forward := n > 0
	if n < 0 {
		n = -n
	}

	count := 0

	for count < n {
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
			u.bot = true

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
// ... and the BOT marker (when the tape moves in reverse) are counted")
// but VMS 7.1 didn't (testdata/drv198's K01). A skip of files leaves
// DEVDEPEND's EOF clear, whatever it passed (K01 and K02).
func (u *TapeUnit) SkipFiles(n int) (TapeResult, error) {
	tape, outcome := u.moving()
	if outcome != TapeOK {
		return TapeResult{Outcome: outcome}, nil
	}

	count, st, err := tape.SpaceFiles(n, n > 0)
	if err != nil {
		u.lost = true

		return TapeResult{Outcome: TapeDataError, Count: count}, err
	}

	switch st {
	case tapeimage.StatusOK:
		return TapeResult{Count: count}, nil
	case tapeimage.StatusLEOT:
		return TapeResult{Outcome: TapeEndOfVolume, Count: count}, nil
	case tapeimage.StatusBOT:
		u.bot = true

		return TapeResult{Outcome: TapeBOT, Count: count}, nil
	}

	u.lost = true

	return TapeResult{Outcome: TapeDataError, Count: count}, nil
}
