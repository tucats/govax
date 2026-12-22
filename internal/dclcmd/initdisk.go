package dclcmd

import (
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/govax/internal/vmserrors"
	"github.com/tucats/ods2/ondisk"
	"github.com/tucats/ods2/volume"
)

// INITIALIZE of a disk with the volume's parameters
// (docs/planning/PHASE-202 - image and incremental backup.md, subtask 16).
//
// The DCL Dictionary's INITIALIZE gives a disk volume's qualifiers:
// /CLUSTER_SIZE, /DATA_CHECK, /DIRECTORIES, /ERASE, /EXTENSION,
// /FILE_PROTECTION, /GROUP, /HEADERS, /[NO]HIGHWATER, /INDEX,
// /MAXIMUM_FILES, /OWNER_UIC, /PROTECTION, /[NO]SHARE, /STRUCTURE,
// /SYSTEM, /USER_NAME, and /WINDOWS. diskInit turns them into the
// volume's parameters, rms.DiskInit, by the Dictionary's rules:
//
//   - the owner is /OWNER_UIC, else [1,1] with /SYSTEM, else the caller's
//     group and member 0 with /GROUP, else the caller's UIC;
//   - the volume's protection is /PROTECTION's code, the categories it
//     leaves out taken from the process's default protection; without
//     it, /GROUP gives (S:RWCD,O:RWCD,G:RWCD,W), /NOSHARE alone
//     (S:RWCD,O:RWCD,G,W), and otherwise, /SHARE's default and /SYSTEM's,
//     every access to everyone;
//   - /USER_NAME, 1 to 12 letters and digits, defaults to the caller's
//     user name;
//   - /DATA_CHECK alone is /DATA_CHECK=WRITE;
//   - /ERASE writes zeros over the drive first and sets the volume's
//     ERASE attribute; /NOHIGHWATER clears high-water marking.
//
// /SYSTEM needs a system UIC or SYSPRV. /ACCESSED (ODS-1's), /VERIFIED,
// and a diskette's /DENSITY are taken, changing nothing. /STRUCTURE=1 and
// /BADBLOCKS are refused as not yet supported, and /STRUCTURE=5 as VMS on
// a VAX refuses it. Which status VMS gives for a value out of range, a
// user name that isn't letters and digits, and /SYSTEM refused is
// unconfirmed: govax gives %SYSTEM-F-BADPARAM for the first two and
// %INIT-F-NOPRIV for the third. Whether /GROUP's protection applies
// without /NOSHARE, and whether /SYSTEM's MFD keeps others from
// creating top-level directories, are unconfirmed too: govax applies
// /GROUP's protection whenever it is given and leaves the MFD as
// INITIALIZE always makes it.

// DiskInitializeOptions are INITIALIZE's qualifiers that only a disk
// takes. A zero field is the qualifier left out; its Has field, where
// there is one, says a zero was given.
type DiskInitializeOptions struct {
	ClusterSize  uint32
	Directories  uint32
	Extension    uint32
	HasExtension bool
	Headers      uint32
	MaxFiles     uint32
	HasMaxFiles  bool
	Windows      uint32

	// FileProtection is /FILE_PROTECTION's code when HasFileProtection.
	FileProtection    string
	HasFileProtection bool

	// Group and System are /GROUP and /SYSTEM; NoShare is /NOSHARE and
	// NoHighWater /NOHIGHWATER.
	Group, System, NoShare, NoHighWater bool

	// DataCheck is /DATA_CHECK's keywords (READ, WRITE), when
	// HasDataCheck; none is WRITE.
	DataCheck    []string
	HasDataCheck bool

	// Index is /INDEX's value: BEGINNING, MIDDLE, END, or BLOCK:n.
	Index string

	// UserName is /USER_NAME, when HasUserName.
	UserName    string
	HasUserName bool

	// Structure is /STRUCTURE's level when HasStructure.
	Structure    uint32
	HasStructure bool

	// BadBlocks is /BADBLOCKS given.
	BadBlocks bool

	// Density is a diskette's /DENSITY keyword (SINGLE, DOUBLE, DD, HD,
	// ED), which changes nothing.
	Density string
}

// The limits of the disk qualifiers' values, from the DCL Dictionary.
const (
	maxExtension    = 65535
	minDirectories  = 16
	maxDirectories  = 16000
	minHeaders      = 16
	maxClusterSize  = 16382
	maxDiskUserName = 12
)

// diskDensities are the diskette densities the DCL Dictionary's
// INITIALIZE/DENSITY lists, with DEFAULT.
var diskDensities = map[string]bool{"SINGLE": true, "DOUBLE": true, "DD": true, "HD": true, "ED": true, "DEFAULT": true}

// IsDiskDensity reports whether text is one of a diskette's densities.
func IsDiskDensity(text string) bool {
	return diskDensities[strings.ToUpper(strings.TrimSpace(text))]
}

// diskInit is the volume's parameters INITIALIZE gives a disk labeled
// label, from o's qualifiers and the caller's defaults.
func (c *Context) diskInit(label string, o InitializeOptions) (rms.DiskInit, error) {
	d := o.Disk
	in := rms.DiskInit{Label: label, Owner: c.processUIC(), OwnerName: c.userName()}

	if o.HasDensity {
		// A tape's density on a disk.
		return in, vmserrors.New(vmserrors.SS_BADPARAM)
	}

	if d.HasStructure {
		switch d.Structure {
		case 2:
		case 1:
			return in, vmserrors.New(vmserrors.GOVAX_NOTYET, "INITIALIZE/STRUCTURE=1")
		default:
			return in, vmserrors.New(vmserrors.SS_BADPARAM)
		}
	}

	if d.BadBlocks {
		return in, vmserrors.New(vmserrors.GOVAX_NOTYET, "INITIALIZE/BADBLOCKS")
	}

	if err := d.checkRanges(); err != nil {
		return in, err
	}

	in.ClusterSize = uint16(d.ClusterSize)
	in.Directories = d.Directories
	in.Headers = d.Headers
	in.Windows = uint8(d.Windows)

	if d.HasExtension {
		in.Extension = uint16(d.Extension)
	}

	if d.HasMaxFiles {
		in.MaxFiles = d.MaxFiles
	}

	if d.HasUserName {
		in.OwnerName = strings.ToUpper(d.UserName)
	}

	if d.System {
		if err := c.systemVolumePrivilege(); err != nil {
			return in, err
		}
	}

	switch {
	case o.HasOwner:
		in.Owner = o.Owner

		// An owner given leaves the owner name blank unless /USER_NAME
		// gives one: VMS 7.1's INITIALIZE/OWNER_UIC=[200,201] did
		// (testdata/inc202's source.dsk, its home block and its image
		// save's volume record). Unconfirmed for /SYSTEM and /GROUP,
		// which keep the user's name.
		if !d.HasUserName {
			in.OwnerName = ""
		}
	case d.System:
		in.Owner = 1<<16 | 1
	case d.Group:
		in.Owner = c.processUIC() &^ 0xFFFF
	}

	protection, err := c.diskProtection(o)
	if err != nil {
		return in, err
	}

	in.VolumeProtection = protection

	if d.HasFileProtection {
		code, err := c.parseVolumeProtection(d.FileProtection, security.ParseProtection)
		if err != nil {
			return in, err
		}

		in.FileProtection = code
	}

	if err := d.placeIndex(&in); err != nil {
		return in, err
	}

	in.Characteristics = d.characteristics(o.Erase)
	in.Erase = o.Erase

	return in, nil
}

// checkRanges refuses a value outside the range the DCL Dictionary gives
// its qualifier, with %SYSTEM-F-BADPARAM (unconfirmed).
func (d DiskInitializeOptions) checkRanges() error {
	bad := (d.Windows != 0 && (d.Windows < minWindows || d.Windows > maxWindows)) ||
		(d.HasExtension && d.Extension > maxExtension) ||
		(d.Directories != 0 && (d.Directories < minDirectories || d.Directories > maxDirectories)) ||
		(d.Headers != 0 && d.Headers < minHeaders) ||
		(d.ClusterSize > maxClusterSize) ||
		(d.HasUserName && !validDiskUserName(d.UserName))

	if bad {
		return vmserrors.New(vmserrors.SS_BADPARAM)
	}

	return nil
}

// validDiskUserName reports whether name is /USER_NAME's 1 to 12 letters
// and digits.
func validDiskUserName(name string) bool {
	if name == "" || len(name) > maxDiskUserName {
		return false
	}

	for _, r := range name {
		if !('A' <= r && r <= 'Z' || 'a' <= r && r <= 'z' || '0' <= r && r <= '9') {
			return false
		}
	}

	return true
}

// placeIndex sets in's index file position from /INDEX.
func (d DiskInitializeOptions) placeIndex(in *rms.DiskInit) error {
	position := strings.ToUpper(strings.TrimSpace(d.Index))

	switch {
	case position == "" || position == "MIDDLE":
		in.Index = volume.IndexMiddle
	case position == "BEGINNING":
		in.Index = volume.IndexBeginning
	case position == "END":
		in.Index = volume.IndexEnd
	case strings.HasPrefix(position, "BLOCK:") || strings.HasPrefix(position, "BLOCK="):
		lbn, err := strconv.ParseUint(position[len("BLOCK:"):], 10, 32)
		if err != nil {
			return vmserrors.New(vmserrors.SS_BADPARAM)
		}

		in.Index, in.IndexLBN = volume.IndexAtLBN, uint32(lbn)
	default:
		return vmserrors.New(vmserrors.SS_BADPARAM)
	}

	return nil
}

// characteristics are the home block's volume characteristics the
// qualifiers ask for.
func (d DiskInitializeOptions) characteristics(erase bool) uint16 {
	var v uint16

	if d.HasDataCheck {
		if len(d.DataCheck) == 0 {
			v |= ondisk.VchWriteCheck
		}

		for _, k := range d.DataCheck {
			switch strings.ToUpper(k) {
			case "READ":
				v |= ondisk.VchReadCheck
			case "WRITE":
				v |= ondisk.VchWriteCheck
			}
		}
	}

	if erase {
		v |= ondisk.VchErase
	}

	if d.NoHighWater {
		v |= ondisk.VchNoHighWater
	}

	return v
}

// The volume protections /GROUP and /NOSHARE give, as a protection mask
// (a set bit denies): (S:RWCD,O:RWCD,G:RWCD,W) and (S:RWCD,O:RWCD,G,W).
const (
	groupVolumeProtection   = 0xF000
	noShareVolumeProtection = 0xFF00
)

// diskProtection is the volume's protection INITIALIZE's qualifiers give.
func (c *Context) diskProtection(o InitializeOptions) (uint16, error) {
	switch {
	case o.HasProtection:
		return c.parseVolumeProtection(o.Protection, func(text string, base security.Protection) (security.Protection, error) {
			// A disk volume's access letters are R, W, C, and D, and E is
			// taken as C, by the DCL Dictionary.
			code, err := security.ParseProtectionLetters(text, base, security.VolumeLetters)
			if _, badLetter := err.(security.ErrBadAccess); badLetter {
				return security.ParseProtection(text, base)
			}

			return code, err
		})
	case o.Disk.Group:
		return groupVolumeProtection, nil
	case o.Disk.NoShare:
		return noShareVolumeProtection, nil
	default:
		return 0, nil
	}
}

// parseVolumeProtection reads a protection code with parse, the
// categories it leaves out taken from the process's default protection;
// a code that doesn't parse is %SYSTEM-F-BADPARAM.
func (c *Context) parseVolumeProtection(text string, parse func(string, security.Protection) (security.Protection, error)) (uint16, error) {
	var base security.Protection

	if c.RTL != nil && c.RTL.Process != nil {
		base = security.Protection(c.RTL.Process.DefaultProtection)
	}

	code, err := parse(text, base)
	if err != nil {
		return 0, vmserrors.New(vmserrors.SS_BADPARAM)
	}

	return uint16(code), nil
}

// systemVolumePrivilege is /SYSTEM's: a system UIC (a group no higher
// than MAXSYSGROUP) or SYSPRV, else %INIT-F-NOPRIV (unconfirmed).
func (c *Context) systemVolumePrivilege() error {
	if c.RTL == nil || c.RTL.Process == nil {
		return nil
	}

	if c.processUIC()>>16 <= c.RTL.Process.MaxSysGroup {
		return nil
	}

	if c.RTL.CommandPrivilege("INITIALIZE/SYSTEM") != 0 {
		return mountFailure(vmserrors.INIT_NOPRIV)
	}

	return nil
}

// userName is the caller's user name, or SYSTEM's without a process.
func (c *Context) userName() string {
	if c.RTL != nil && c.RTL.Process != nil && c.RTL.Process.Username != "" {
		return strings.ToUpper(strings.TrimSpace(c.RTL.Process.Username))
	}

	return "SYSTEM"
}
