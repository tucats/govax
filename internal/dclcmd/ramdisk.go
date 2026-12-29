package dclcmd

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/tucats/gopackages/app-cli/settings"

	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// This file is DEFINE/DEVICE of an MD device, a RAM disk
// (docs/planning/PHASE-96 - RAM disk.md, Decision 5): an ODS-2 volume
// whose blocks are kept in govax's own memory, named as VMS's DECram
// disks are, MDA0, MDA1, and so on. RMS keeps each disk's memory
// (internal/rms's ramdisk.go); this file chooses the unit, its size, and
// holds the disks to their limit, and gives the device its record.
//
// A RAM disk's size counts against a limit on all of them together, so
// that a user can't use up the host's memory by mistake. The limit counts
// each disk's defined size, not what's on it now: the memory is taken only
// as blocks are written, but a disk can't grow past what was allowed when
// it was defined.

// The configuration keys for RAM disks (HELP CONFIGURATION KEYS); each is
// in cmd/govax's configKeys.
const (
	// RAMDiskSizeSetting is a disk's size, in blocks, when DEFINE/DEVICE
	// gives no /MAXBLOCK.
	RAMDiskSizeSetting = "vax.ramdisk.size"

	// RAMDiskLimitSetting is the most blocks all RAM disks may total.
	RAMDiskLimitSetting = "vax.ramdisk.limit"

	// RAMDiskUserSetting is the most blocks one username's RAM disks may
	// total, over all of its jobs, on a multiuser system (docs/planning/
	// PHASE-148 - volumes among users.md, Decision 10).
	RAMDiskUserSetting = "vax.ramdisk.user"
)

// The keys' defaults: a disk of 65,536 blocks (32 MB), a total of 512,000
// blocks (250 MB), and one disk of the default size for each user.
const (
	DefaultRAMDiskSize  = 65536
	DefaultRAMDiskLimit = 512000
	DefaultRAMDiskUser  = 65536
)

// RAMDiskKeys returns the RAM disk keys, for cmd/govax's configKeys and
// its audit, which checks each with ParseRAMDiskBlocks.
func RAMDiskKeys() []string {
	return []string{RAMDiskSizeSetting, RAMDiskLimitSetting, RAMDiskUserSetting}
}

// ParseRAMDiskBlocks reads a RAM disk key's value: a number of blocks, in
// decimal or as %X and hex digits, at least rms.MinimumMemoryBlocks. It
// reports false for anything else.
func ParseRAMDiskBlocks(text string) (uint32, bool) {
	text = strings.TrimSpace(text)
	base := 10

	if len(text) > 2 && strings.EqualFold(text[:2], "%x") {
		text, base = text[2:], 16
	}

	v, err := strconv.ParseUint(text, base, 32)
	if err != nil || v < rms.MinimumMemoryBlocks {
		return 0, false
	}

	return uint32(v), true
}

// ramDiskSetting is key's value, read now, or def when it isn't set or
// isn't a value ParseRAMDiskBlocks takes (which govax warned of at
// startup).
func ramDiskSetting(key string, def uint32) uint32 {
	if !settings.Exists(key) {
		return def
	}

	if v, ok := ParseRAMDiskBlocks(settings.Get(key)); ok {
		return v
	}

	return def
}

// ramDiskName matches an MD device's name: MDc, a controller, or MDcu, a
// unit, with any leading "_" and trailing ":" already taken off.
var ramDiskName = regexp.MustCompile(`^MD[A-Z][0-9]*$`)

// RAMDiskName reports whether name (as DEFINE/DEVICE or MOUNT was given
// it, perhaps "_MDA0:") names an MD device, and returns it in its plain
// form, "MDA0" or "MDA".
func RAMDiskName(name string) (string, bool) {
	name = strings.ToUpper(strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(name), "_"), ":"))

	return name, ramDiskName.MatchString(name)
}

// ramDiskChar is an MD device's DEVCHAR: an ordinary disk's
// characteristics (file-oriented, directory-structured, random access,
// available, shareable, input and output). $GETDVI adds MNT, and SWL for a
// read-only mount, while a volume is mounted.
var ramDiskChar = func() uint32 {
	var c uint32

	for _, bit := range []string{"FOD", "DIR", "RND", "AVL", "SHR", "IDV", "ODV"} {
		c |= vmsdef.Symbols["DEV$M_"+bit]
	}

	return c
}()

// DefineDeviceCommand is the console's DEFINE/DEVICE: a RAM disk for an
// MD device's name (defineRAMDisk), and otherwise a device record with
// opts' settings, as it has always been (DefineDevice). log is false for
// /NOLOG, which only an MD device's definition reads.
func (c *Context) DefineDeviceCommand(name string, opts iodev.DeviceOptions, log bool) error {
	if plain, ok := RAMDiskName(name); ok {
		return c.defineRAMDisk(plain, opts, log)
	}

	c.DefineDevice(name, opts)

	return nil
}

// defineRAMDisk defines the MD device name (MDA, the controller's lowest
// unit not defined yet; MDA3, that unit) as a RAM disk:
//
//   - the process needs CMKRNL (%SYSTEM-F-NOPRIV), except that on a
//     multiuser system a process without it defines a user's RAM disk
//     (userRAMDisk);
//   - a unit another job's user disk, or allocated to a process outside
//     the caller's tree, is %SYSTEM-W-DEVALLOC;
//   - a /DEVCLASS or /DEVTYPE other than a disk and RAM_DISK conflicts
//     (%CLI-W-CONFLICT);
//   - its size is /MAXBLOCK, or vax.ramdisk.size, or 65,536 blocks, and
//     at least 100 (%GOVAX-E-RAMSIZE);
//   - it mustn't be mounted (%SYSTEM-F-DEVMOUNT);
//   - with it at that size, the RAM disks mustn't total more than
//     vax.ramdisk.limit blocks (%GOVAX-E-RAMLIMIT and -GOVAX-I-RAMKEY).
//
// A unit defined again loses the volume it held and gets its new size.
// Its record is a disk's, of type DT$_RAM_DISK, with /CLUSTER and
// /VOLNAME kept for its first mount; DEFINE/DEVICE's other qualifiers are
// kept as for any device. Unless /NOLOG, a verbose console says which unit
// was made:
//
//	%GOVAX-I-RAMDISK, _MDA0: defined, 20000 blocks
func (c *Context) defineRAMDisk(name string, opts iodev.DeviceOptions, log bool) error {
	var owner rms.MemoryOwner

	privileged := c.commandPrivilege("DEFINE_DEVICE_MD")
	if privileged != nil {
		if c.RTL == nil || !c.RTL.Multiuser() {
			return privileged
		}

		owner = rms.MemoryOwner{User: c.RTL.Process.Username, Job: c.RTL.JobMaster()}
	}

	if (opts.DevClass != 0 && opts.DevClass != iodev.DeviceClassDisk) ||
		(opts.DevType != 0 && opts.DevType != iodev.DeviceTypeRAMDisk) {
		return vmserrors.New(vmserrors.CLI_CONFLICT)
	}

	unit := c.ramDiskUnit(name)

	size := opts.MaxBlock
	if size == 0 {
		size = ramDiskSetting(RAMDiskSizeSetting, DefaultRAMDiskSize)
	}

	if size < rms.MinimumMemoryBlocks {
		return vmserrors.New(vmserrors.GOVAX_RAMSIZE, uint32(rms.MinimumMemoryBlocks), size)
	}

	if err := c.ramDiskTaken(unit, owner, privileged); err != nil {
		return err
	}

	if _, mounted := c.Mounts.Lookup(unit); mounted {
		return vmserrors.New(vmserrors.SS_DEVMOUNT, unit)
	}

	discarded := c.Mounts.MemoryHasVolume(unit)
	before, _ := c.Mounts.MemoryOwnerOf(unit)
	limit := ramDiskSetting(RAMDiskLimitSetting, DefaultRAMDiskLimit)
	quota := ramDiskSetting(RAMDiskUserSetting, DefaultRAMDiskUser)

	if err := c.Mounts.DefineMemoryFor(unit, size, limit, owner, quota); err != nil {
		return c.ramDiskRefusal(err, unit)
	}

	opts.DevClass = iodev.DeviceClassDisk
	opts.DevType = iodev.DeviceTypeRAMDisk
	opts.DevChar |= ramDiskChar
	opts.MaxBlock = size

	// A disk's buffer is a block, unless /DEVBUFSIZ said otherwise.
	if opts.DevBufSize == 0 {
		opts.DevBufSize = 512
	}
	d := c.Devices.Redefine(unit, opts)

	// A user's disk is allocated to its job; one that was a user's and is
	// now the system's is given back.
	switch {
	case owner.Job != 0 && !d.Allocated():
		d.Allocate(owner.Job, ramDiskAllocationMode)
	case owner.Job == 0 && before.Job != 0 && d.Allocated() && d.AllocMode == ramDiskAllocationMode:
		d.Deallocate()
	}

	if log {
		tail := ""
		if discarded {
			tail = ", previous contents discarded"
		}

		c.info(vmserrors.New(vmserrors.GOVAX_RAMDISK, "_"+unit+":", size, tail))
	}

	return nil
}

// ramDiskAllocationMode is the access mode a user's RAM disk is
// allocated to its job in: kernel, so that neither DEALLOCATE (supervisor
// mode) nor a DISMOUNT, which undoes only MOUNT's own executive-mode
// allocation, gives it up while the job lives (govax's choice).
const ramDiskAllocationMode = uint32(registers.Kernel)

// ramDiskTaken says why the process may not define unit as a RAM disk
// (nil if it may): %SYSTEM-W-DEVALLOC if it is a user's disk of another
// job, or its device is allocated to a process outside the caller's
// tree; and privileged, the gate's refusal, if the caller (who lacks
// CMKRNL when privileged isn't nil) would redefine a system disk.
func (c *Context) ramDiskTaken(unit string, owner rms.MemoryOwner, privileged error) error {
	if c.RTL == nil {
		return nil
	}

	if have, ok := c.Mounts.MemoryOwnerOf(unit); ok {
		switch {
		case have.Job != 0 && have.Job != c.RTL.JobMaster():
			return vmserrors.New(vmserrors.SS_DEVALLOC)
		case have.Job == 0 && owner.Job != 0:
			return privileged
		}
	}

	if d, found := c.Devices.Find(unit); found && d.Allocated() && !c.RTL.InTreeOf(d.PID) {
		return vmserrors.New(vmserrors.SS_DEVALLOC)
	}

	return nil
}

// ramDiskUnit is the unit name names: itself if it has a unit number, and
// for a controller alone (MDA) the controller's lowest unit that isn't a
// device yet. Unlike MOUNT's ResolveUnit, which takes the lowest unit
// with nothing mounted, this takes one not defined, since a RAM disk must
// be defined before it's mounted.
func (c *Context) ramDiskUnit(name string) string {
	if last := name[len(name)-1]; last >= '0' && last <= '9' {
		return name
	}

	for n := 0; ; n++ {
		unit := fmt.Sprintf("%s%d", name, n)
		if _, found := c.Devices.Find(unit); !found {
			return unit
		}
	}
}

// ramDiskRefusal turns DefineMemory's failure into the command's. Over
// the limit, it shows the two messages itself, the second naming the key
// that sets the limit:
//
//	%GOVAX-E-RAMLIMIT, RAM disks would total 540000 blocks, over the limit of 512000
//	-GOVAX-I-RAMKEY, the limit is configuration key vax.ramdisk.limit
//
// Over a user's quota, the same, naming vax.ramdisk.user:
//
//	%GOVAX-E-RAMQUOTA, your RAM disks would total 70000 blocks (quota 65536)
//	-GOVAX-I-RAMKEY, the limit is configuration key vax.ramdisk.user
func (c *Context) ramDiskRefusal(err error, unit string) error {
	var (
		over  *rms.MemoryLimitError
		quota *rms.MemoryQuotaError
	)

	switch {
	case errors.As(err, &over):
		first := vmserrors.New(vmserrors.GOVAX_RAMLIMIT, over.Total, over.Limit)
		c.Printf("%%%s\n", first)
		c.Printf("-%s\n", vmserrors.New(vmserrors.GOVAX_RAMKEY, RAMDiskLimitSetting))

		return vmserrors.InhibitMessage(first)
	case errors.As(err, &quota):
		first := vmserrors.New(vmserrors.GOVAX_RAMQUOTA, quota.Total, quota.Quota)
		c.Printf("%%%s\n", first)
		c.Printf("-%s\n", vmserrors.New(vmserrors.GOVAX_RAMKEY, RAMDiskUserSetting))

		return vmserrors.InhibitMessage(first)
	case errors.Is(err, rms.ErrMounted):
		return vmserrors.New(vmserrors.SS_DEVMOUNT, unit)
	}

	return vmserrors.Wrap(vmserrors.SS_NOMOUNT, rms.ExplainOwn(err, true), unit)
}

// mountRAMDisk is MOUNT of the MD device unit, a RAM disk
// (docs/planning/PHASE-96 - RAM disk.md, Decisions 4 and 6). label is
// MOUNT's second parameter, which for a RAM disk is the volume label:
//
//   - a unit DEFINE/DEVICE hasn't made a RAM disk is %MOUNT-F-NOSUCHDEV,
//     as VMS's MOUNT says it of any device the system hasn't (MOUNT makes
//     no MD device, as it would a DU one: it wouldn't know the size), and
//     one mounted already %MOUNT-F-DEVMOUNT;
//   - the first mount gives the disk a new, empty volume, labeled label,
//     or the record's /VOLNAME, or the unit's name, with the record's
//     /CLUSTER, owned by the mounting process's UIC, and with no volume
//     protection (S:RWED,O:RWED,G:RWED,W:RWED), so each directory's own
//     protection decides; it must be writable (%GOVAX-W-RAMNOWRITE);
//   - a later mount finds the volume as the last DISMOUNT left it; a label
//     given must be the volume's (%MOUNT-F-INCVOLLABEL), and with none any
//     volume mounts.
//
// The rest is any volume's: the kind and owner o, DISK$label, and the
// MOUNTED message unless log is false.
func (c *Context) mountRAMDisk(unit, label string, write, log bool, o rms.Ownership) error {
	if !c.Mounts.IsMemory(unit) {
		return mountFailure(vmserrors.MOUNT_NOSUCHDEV)
	}

	if have, _ := c.Mounts.MemoryOwnerOf(unit); have.Job != 0 && c.RTL != nil && have.Job != c.RTL.JobMaster() {
		return mountFailure(vmserrors.MOUNT_DEVALLOC)
	}

	if _, mounted := c.Mounts.Lookup(unit); mounted {
		return mountFailure(vmserrors.MOUNT_DEVMOUNT)
	}

	// The label as given, for a later mount's check: a label must be the
	// volume's exactly, as a drive's must ($MOUNT's VOLNAM in lower case
	// was VMS 7.1's INCVOLLABEL, testdata/mnt193's C cases; MOUNT's
	// grammar has made a label typed unquoted upper case already).
	given := strings.TrimSpace(label)
	label = strings.ToUpper(given)
	first := !c.Mounts.MemoryHasVolume(unit)

	opts := rms.MemoryVolume{Label: label, Owner: security.UIC(c.processUIC())}

	if first {
		if !write {
			return vmserrors.New(vmserrors.GOVAX_RAMNOWRITE, "_"+unit+":")
		}

		if d, found := c.Devices.Find(unit); found {
			if opts.Label == "" {
				opts.Label = strings.ToUpper(strings.TrimSpace(d.VolName))
			}

			opts.ClusterSize = uint16(d.Cluster)
		}

		if opts.Label == "" {
			opts.Label = unit
		}

		// The label becomes the volume's and its DISK$label logical
		// name, so it must be a name: a colon typed after it, as after
		// a device, would make DISK$PROJECT:.
		if !validVolumeLabel(opts.Label) {
			return vmserrors.New(vmserrors.GOVAX_RAMLABEL, opts.Label)
		}
	}

	// A label that a volume of the same domain has is refused, as a
	// pack's is (labelTaken): before the first mount makes the volume,
	// whose label is known now.
	if first {
		if err := c.labelTaken(opts.Label, o, unit); err != nil {
			return err
		}
	}

	if err := c.Mounts.MountMemoryAs(unit, write, opts, o); err != nil {
		return vmserrors.Wrap(vmserrors.SS_NOMOUNT, rms.ExplainOwn(err, true), unit)
	}

	// A later mount's label is checked against the volume's, which can
	// only be read once it's mounted.
	if !first && given != "" {
		have, _ := c.Mounts.VolumeLabel(unit)
		if strings.TrimSpace(have) != given {
			_ = c.Mounts.Dismount(unit)

			return vmserrors.New(vmserrors.MOUNT_INCVOLLABEL)
		}
	}

	// A later mount's label is refused if a volume of the same domain
	// has it, as the first mount's was before the volume was made.
	if !first {
		have, _ := c.Mounts.VolumeLabel(unit)
		if err := c.labelTaken(have, o, unit); err != nil {
			_ = c.Mounts.Dismount(unit)

			return err
		}
	}

	c.defineVolumeName(unit)

	if log {
		c.reportMounted(unit, false)
	}

	return nil
}

// validVolumeLabel reports whether label can be a new RAM disk volume's
// label: 1 to 12 characters (a Files-11 disk's limit, the DCL
// Dictionary's MOUNT), each a letter, a digit, a dollar sign, an
// underscore, or a hyphen, so that DISK$label is a logical name that can
// be typed. The character set is govax's choice: VMS's MOUNT doesn't make
// volumes, and its INITIALIZE takes any ANSI character.
func validVolumeLabel(label string) bool {
	if label == "" || len(label) > 12 {
		return false
	}

	for _, r := range label {
		switch {
		case r >= 'A' && r <= 'Z', r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '$', r == '_', r == '-':
		default:
			return false
		}
	}

	return true
}
