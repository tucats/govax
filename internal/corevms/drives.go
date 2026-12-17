package corevms

import (
	"regexp"
	"strings"

	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/vmsdef"
)

// The disk drives a govax system has from the start
// (docs/planning/PHASE-191 - containers and devices.md, Decision 11): the
// first eight units of every disk controller, as a VAX has the drives
// its controllers were built with. A drive is empty until a container is
// attached to it (a pack loaded), and nothing in the device table speaks
// for it until something names it: then FindDrive makes its record, so
// that $GETDVI and SHOW DEVICE of DUA3 answer as VMS 7.1 answered of its
// empty drive (testdata/mnt191's A01 and A02), and MOUNT finds it empty.
// SHOW DEVICE D lists a drive once its record is made. The eight are
// govax's choice; VMS's drives are the hardware's.

// startingDrive is the name of a drive the system has from the start: a
// disk's device type (D and a letter), a controller letter, and a unit
// from 0 to 7. A RAM disk (MD) isn't one: DEFINE/DEVICE makes those.
var startingDrive = regexp.MustCompile(`^D[A-Z][A-Z][0-7]$`)

// StartingDrive reports whether name ("DUA3", "_NODE$DUA3:") is one of
// the drives the system has from the start.
func StartingDrive(name string) bool {
	name = strings.ToUpper(strings.TrimSuffix(strings.TrimPrefix(name, "_"), ":"))
	if i := strings.LastIndexByte(name, '$'); i >= 0 {
		name = name[i+1:]
	}

	return startingDrive.MatchString(name)
}

// DriveDevChar is DVI$_DEVCHAR of a disk drive with no mount yet: random
// access, input and output, error logging, available, shareable,
// file-oriented, directory-structured, as VMS 7.1 gave its drives,
// loaded or empty (%X1C454008, testdata/mnt191's A02). RCT
// (DEV$M_RCT) comes with the drive's first mount.
var DriveDevChar = vmsdef.Symbols["DEV$M_RND"] | vmsdef.Symbols["DEV$M_ODV"] | vmsdef.Symbols["DEV$M_IDV"] |
	vmsdef.Symbols["DEV$M_ELG"] | vmsdef.Symbols["DEV$M_AVL"] | vmsdef.Symbols["DEV$M_SHR"] |
	vmsdef.Symbols["DEV$M_FOD"] | vmsdef.Symbols["DEV$M_DIR"]

// emptyDriveType is the type an empty drive that has never held a pack
// reports: RX50, what VMS 7.1 gave simh's empty unit (testdata/mnt191's
// A02; unconfirmed for real hardware, whose drive knows its own type).
const emptyDriveType = "RX50"

// FindDrive is the device record of name, as Devices.Find finds it, or,
// for a drive the system has from the start that nothing has named yet,
// a record made now for it, empty.
func (env *Environment) FindDrive(name string) (*iodev.Device, bool) {
	if d, found := env.Devices.Find(name); found {
		return d, true
	}

	if !StartingDrive(name) {
		return nil, false
	}

	opts, _ := iodev.DiskTypeOptions(emptyDriveType)
	opts.MediaName = emptyDriveType
	opts.DevChar = DriveDevChar
	opts.MaxBlock = 0

	name = strings.ToUpper(strings.TrimSuffix(strings.TrimPrefix(name, "_"), ":"))
	if i := strings.LastIndexByte(name, '$'); i >= 0 {
		name = name[i+1:]
	}

	return env.Devices.Define(name, opts), true
}
