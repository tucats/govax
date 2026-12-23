package rms

import (
	"errors"

	"github.com/tucats/govax/internal/tapeimage"
)

// Reels in tape drives (docs/planning/PHASE-197 - tapes plan and
// containers.md, Decisions 6 and 7).
//
// A tape reel is a container too: a host file in SIMH's tape image
// format (docs/planning/TAPE-FORMAT.md), put in a tape drive as a disk
// container is put in a disk drive, by the same Attach and Detach, held
// open from its attach to its detach. What differs is what is opened:
//
//   - The file isn't a run of 512-byte blocks but a sequence of
//     records and tape marks, each length-prefixed, so no size is
//     wrong: an empty file is a blank reel, never written.
//   - The open file is wrapped in a tapeimage.Tape, which keeps the
//     reel's position (a byte offset) and finds where its good data
//     ends by scanning it once, at the attach, as simh does.
//   - A reel can be made, empty, by the attach that names it
//     (AttachOptions.Create: SYSMAN's CONTAINER ATTACH/CREATE), and
//     only then: a mistyped name isn't quietly a blank tape.
//
// rms is the one owner of an attached reel (Decision 7): the magtape
// driver (Phase 198) reads and writes it through MountTable.Tape, so a
// reel has one position, whoever moves it.

// DefaultTapeCapacity is a reel's length when its attach names none:
// the 188,743,680 bytes of file position, metadata included, that simh
// gives a TU81's reel (Decision 5). At or past it the drive reports the
// end of the tape (EOT), and writes go on, as a real reel has tape past
// its EOT marker, up to the reel's physical end
// (tapeimage.Tape.PhysicalEnd).
const DefaultTapeCapacity = 188_743_680

// NoTapeCapacity is AttachOptions.Capacity for a reel with no capacity:
// no end-of-tape marker ever, as simh's CAPACITY=0 (docs/planning/
// PHASE-198 - magtape driver.md, Decision 6).
const NoTapeCapacity = -1

// errCreateDisk is Attach's refusal of AttachOptions.Create for a disk
// drive: a disk container has a size, which an attach doesn't say
// (INITIALIZE/CONTAINER makes one).
var errCreateDisk = errors.New("rms: only a tape reel is made by its attach")

// errTapeNotVolume is what a mount or an INITIALIZE of a disk volume
// meets in a tape drive: a reel holds no Files-11 volume. (MOUNT and
// INITIALIZE of a tape are Phase 199's.)
var errTapeNotVolume = errors.New("a tape reel holds no Files-11 volume")

// openTapeAttachment finishes openAttachment for a reel: the open file
// f, whose identity is info, as a tapeimage.Tape at its beginning (BOT),
// write-locked as locked says. The scan of the reel is the only read
// here; a reel that doesn't scan cleanly is still attached, as simh
// attaches it, its good data ending where the scan stopped, so that a
// damaged tape's readable part can be read.
func openTapeAttachment(key, path string, o AttachOptions, a *attachment, locked bool) (*attachment, error) {
	capacity := o.Capacity

	switch capacity {
	case 0:
		capacity = DefaultTapeCapacity
	case NoTapeCapacity:
		capacity = 0
	}

	tape, _, err := tapeimage.Open(a.file, tapeimage.Options{Capacity: capacity, WriteLocked: locked})
	if err != nil {
		_ = a.file.Close()

		return nil, &ContainerOpenError{Path: path, Device: key, Err: err}
	}

	a.tape = tape
	a.Device = key
	a.Name = o.Name
	a.Path = path
	a.WriteLocked = locked
	a.Kind = o.Kind
	a.Tape = true
	a.step = o.Step
	a.Stepping = o.Step != nil
	a.Stacked = o.Stacked
	a.Vault = o.Vault

	if a.Name == "" {
		a.Name = path
	}

	return a, nil
}

// Tape is the reel in device's tape drive, and whether the drive holds
// one: the open tape image every read, write, and space of the drive
// goes through. A disk drive's container, or an empty drive, is false.
func (t *MountTable) Tape(device string) (*tapeimage.Tape, bool) {
	a, ok := t.attached[normalizeDeviceName(device)]
	if !ok || a.tape == nil {
		return nil, false
	}

	return a.tape, true
}
