package dclcmd

import (
	"errors"
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/containerkind"
	"github.com/tucats/govax/internal/containerlist"
	"github.com/tucats/govax/internal/hostpath"
	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
)

// Containers put in disk drives and taken out (docs/planning/PHASE-191 -
// containers and devices.md, Decisions 1, 6, 7, and 8): the one place
// that decides who may attach which container to which drive, for
// SYSMAN's CONTAINER ATTACH and DETACH, MOUNT/CONTAINER, and the command
// line's --attach. Each front end gives the refusal its own facility's
// message (ContainerError).
//
// The rules:
//
//   - The command line's and the configuration's containers (Trusted)
//     are the host user's: no privilege, no list, no gate.
//   - Anyone else needs OPER.
//   - With containers.json in the profile's root, the container is a
//     name the list gives, and nothing else; OPER is enough. A list that
//     can't be used refuses every name (it fails closed), and the
//     operators are told why.
//   - With no list, the container is a host path, and the host gate is
//     asked too (corevms.Environment.HostCommandAllowed: SYSPRV in a
//     multiuser system, and never for a remote job while
//     vax.multiuser.host is false).
//
// The drive is a disk's name with a unit (DUA1); a device of that name
// that isn't a disk is refused, and one that doesn't exist is made, as
// MOUNT makes one, sized from the container.
//
// Or the drive is a tape drive (MUA0), and the container a reel, a SIMH
// tape image (docs/planning/PHASE-197 - tapes plan and containers.md,
// Decisions 4 and 6). A tape drive is never made by an attach: it must
// have been defined, as STARTUP.COM defines MUA0: to MUA3:, so a site
// decides how many it has; a tape drive's name that names no device is
// SS$_NOSUCHDEV. Only a reel is made by its attach (Create), empty, when
// the file doesn't exist.

// ContainerRequest is an attach.
type ContainerRequest struct {
	// Device is the drive, as typed: a device or logical name.
	Device string

	// Name is the container, as typed: a host path, or a name from
	// containers.json.
	Name string

	// WriteLocked write-locks the drive (SYSMAN's /NOWRITE).
	WriteLocked bool

	// Kind is how long the attachment lasts: standing, or a mount's.
	Kind rms.AttachKind

	// Trusted is set for the command line's and the configuration's
	// containers: nothing is checked but the drive and the file, and
	// the operators aren't told, as VMS's boot tells them nothing of its
	// drives.
	Trusted bool

	// Create makes the container, an empty reel, when its file doesn't
	// exist (SYSMAN's /CREATE, the command line's --attach-create): for
	// a tape drive only (ContainerCreateDisk otherwise).
	Create bool

	// Capacity is a reel's capacity, as rms.AttachOptions takes it
	// (SYSMAN's /CAPACITY, ParseTapeCapacity's): 0 for vax.tape.capacity's,
	// or else rms's default. A disk drive's attach ignores it.
	Capacity int64

	// Vault marks the container as the vault's (vault.go): loaded by the
	// vault, which may take it out again to load another.
	Vault bool

	// Step makes the reel the first of a series that the drive's
	// stacker loads in turn, each when the one before is unloaded
	// (SYSMAN's /STEP, the command line's --attach-step; reelstep.go):
	// for a tape drive only (ContainerStepDisk otherwise), and a name
	// with a number to count up (ContainerNoSeries otherwise).
	Step bool

	// BesideWriter is rms.AttachOptions': the system volume's, read by a
	// session that isn't the first.
	BesideWriter bool
}

// ContainerProblem is the kind of a refusal.
type ContainerProblem int

const (
	// ContainerNoOper: the process hasn't OPER.
	ContainerNoOper ContainerProblem = iota + 1

	// ContainerHostRefused: no list, and the host gate refused (Status).
	ContainerHostRefused

	// ContainerBadList: containers.json can't be used (Reason).
	ContainerBadList

	// ContainerNotListed: the list has no container called Name.
	ContainerNotListed

	// ContainerBadDevice: Device isn't a disk drive's name (Status,
	// SS$_IVDEVNAM or SS$_NOSUCHDEV), or the device isn't a disk.
	ContainerBadDevice

	// ContainerNotDisk: Device names a device that isn't a disk, or a
	// RAM disk (RAMDisk set).
	ContainerNotDisk

	// ContainerCreateDisk: Create asked of a disk drive, whose
	// container an attach can't make (it has a size).
	ContainerCreateDisk

	// ContainerStepDisk: Step asked of a disk drive.
	ContainerStepDisk

	// ContainerNoSeries: Step asked for a container whose name has no
	// number to count up to the next reel's.
	ContainerNoSeries

	// ContainerFile: rms refused the file or the drive (Err: an
	// *rms.AttachedError, *rms.InUseError, *rms.ContainerBusyError, *rms.NotRegularError,
	// *rms.ContainerOpenError, *rms.NotVolumeError,
	// *rms.VolumeMountedError, *rms.NoMediumError, or
	// *rms.WrongKindError).
	ContainerFile
)

// ContainerError is a refused attach or detach.
type ContainerError struct {
	Problem ContainerProblem

	// Device is the drive, its physical name once known (DUA1), and
	// Name the container as it is to be named in a message: the list's
	// name, or the host path (Listed false).
	Device, Name string
	Listed       bool

	// RAMDisk is set for a drive that is a RAM disk's.
	RAMDisk bool

	// Status is a VMS condition, for ContainerHostRefused and
	// ContainerBadDevice.
	Status uint32

	// Reason is why the list can't be used.
	Reason string

	// Err is rms's error, for ContainerFile.
	Err error
}

func (e *ContainerError) Error() string {
	switch {
	case e.Err != nil:
		return e.Err.Error()
	case e.Reason != "":
		return "containers.json: " + e.Reason
	default:
		return fmt.Sprintf("container %s on %s refused (%d)", e.Name, e.Device, e.Problem)
	}
}

func (e *ContainerError) Unwrap() error { return e.Err }

// privOPER is OPER's bit.
var privOPER = uint64(1) << vmsdef.Symbols["PRV$V_OPER"]

// containerDrive is the drive device names, physical (DUA1), and
// whether it is a tape drive: a disk's name with a unit, a disk if it
// exists; or a tape drive's, which must exist (tapeControllers).
func (c *Context) containerDrive(device string) (name string, tape bool, err error) {
	physical, err := c.mountDevice(strings.TrimSpace(device))
	if err != nil {
		return "", false, &ContainerError{Problem: ContainerBadDevice, Device: device, Status: ssIvDevNam}
	}

	name = strings.TrimSuffix(strings.TrimPrefix(physical, "_"), ":")
	if i := strings.LastIndexByte(name, '$'); i >= 0 {
		name = name[i+1:]
	}

	if !deviceNameValid(name) || !strings.ContainsAny(name, "0123456789") {
		return "", false, &ContainerError{Problem: ContainerBadDevice, Device: name, Status: ssNoSuchDev}
	}

	if _, ram := RAMDiskName(name); ram {
		return "", false, &ContainerError{Problem: ContainerNotDisk, Device: name, RAMDisk: true}
	}

	if c.Devices == nil {
		return name, false, nil
	}

	d, found := c.Devices.Find(name)

	switch {
	case found && d.DevClass == iodev.DeviceClassTape:
		return name, true, nil
	case found && d.DevClass != iodev.DeviceClassDisk:
		return "", false, &ContainerError{Problem: ContainerNotDisk, Device: name}
	case !found && tapeControllerName(name):
		// A tape drive nothing defined: the site hasn't one.
		return "", false, &ContainerError{Problem: ContainerBadDevice, Device: name, Status: ssNoSuchDev}
	}

	return name, false, nil
}

// tapeControllers are the controller names VMS gives tape drives: MU
// (TMSCP: TU81, TK50, TA81, ...), MS (TS11), MT (TM03: TU77, TE16), MK
// (SCSI), and MF (TA78). A drive named for one is a tape drive, so an
// attach to one that hasn't been defined is refused rather than made a
// disk drive.
var tapeControllers = []string{"MU", "MS", "MT", "MK", "MF"}

// TapeDriveName reports whether name (MUA0, a physical device name with
// no node or colon) is a tape drive's by its controller: cmd/govax holds
// --attach's tape drives back until STARTUP.COM has defined them.
func TapeDriveName(name string) bool { return tapeControllerName(strings.ToUpper(name)) }

// tapeControllerName reports whether name (MUA0) is a tape drive's by its
// controller.
func tapeControllerName(name string) bool {
	for _, prefix := range tapeControllers {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}

	return false
}

// mayOperate reports why the process may not put containers in drives
// or take them out: nil when it may (OPER, or no process to ask).
func (c *Context) mayOperate(device string) error {
	if c.RTL == nil || c.RTL.Credentials().Has(privOPER) {
		return nil
	}

	return &ContainerError{Problem: ContainerNoOper, Device: device}
}

// ContainerList is containers.json, nil when there is none; a list that
// can't be used is a *ContainerError, and the operators are told.
func (c *Context) ContainerList() (*containerlist.List, error) {
	list, err := containerlist.Load(c.HostRoot)
	if err == nil {
		return list, nil
	}

	reason := err.Error()

	var listErr *containerlist.Error
	if errors.As(err, &listErr) {
		reason = listErr.Reason
	}

	if c.RTL != nil {
		c.RTL.ContainerNotice("The container list " + containerlist.FileName + " can't be used: " + reason)
	}

	return nil, &ContainerError{Problem: ContainerBadList, Reason: reason}
}

// AttachReel puts the reel at path in the tape drive device for the
// host, out of band (a terminal script's ATTACH REEL; docs/planning/
// PHASE-198 - magtape driver.md, Decision 9): a standing attachment, as
// the command line's --attach makes (AttachStanding), nothing checked
// but the drive and the file, no operator told. writeLocked puts it in
// without its write ring; capacity is SYSMAN's /CAPACITY, in millions of
// bytes, "" for vax.tape.capacity's.
func (c *Context) AttachReel(device, path string, writeLocked bool, capacity string) error {
	physical, tape, err := c.containerDrive(device)
	if err != nil {
		return err
	}

	if !tape {
		return fmt.Errorf("%s is not a tape drive", physical)
	}

	req := ContainerRequest{Device: physical, Name: path, WriteLocked: writeLocked, Kind: rms.AttachStanding, Trusted: true}

	if capacity != "" {
		n, ok := ParseTapeCapacity(capacity)
		if !ok {
			return fmt.Errorf("%q is not a capacity", capacity)
		}

		req.Capacity = n
	}

	_, err = c.AttachContainer(req)

	return err
}

// DetachReel takes the reel out of the tape drive device for the host,
// out of band (a terminal script's DETACH REEL), no operator told. A
// mounted tape must be dismounted first, unless its drive is empty. An empty drive is left as it
// is, as simh's DETACH leaves a unit with nothing attached, so that a
// connection's TAPE_UNLOAD may come before any load (testdata/rms200b's
// LOADSET).
func (c *Context) DetachReel(device string) error {
	physical, tape, err := c.containerDrive(device)
	if err != nil {
		return err
	}

	if !tape {
		return fmt.Errorf("%s is not a tape drive", physical)
	}

	// A mounted tape's reel stays, but for a drive the tape ACP has
	// emptied, waiting for the next volume of a set (Phase 200), which
	// has none to take out.
	if _, mounted := c.Mounts.TapeMounted(physical); mounted {
		if _, loaded := c.Mounts.Tape(physical); loaded {
			return &rms.VolumeMountedError{Device: physical}
		}
	}

	err = c.Mounts.Detach(physical)

	var empty *rms.NoMediumError
	if errors.As(err, &empty) {
		return nil
	}

	return err
}

// AttachDisk puts the container at path in the disk drive device for
// the host, out of band, as AttachReel puts a reel in a tape drive (a
// terminal script's ATTACH DISK; docs/planning/PHASE-202 - image and
// incremental backup.md, Decision 2): a standing attachment, nothing
// checked but the drive and the file, no operator told. writeLocked
// puts it in write-locked.
func (c *Context) AttachDisk(device, path string, writeLocked bool) error {
	physical, tape, err := c.containerDrive(device)
	if err != nil {
		return err
	}

	if tape {
		return fmt.Errorf("%s is not a disk drive", physical)
	}

	_, err = c.AttachContainer(ContainerRequest{Device: physical, Name: path, WriteLocked: writeLocked, Kind: rms.AttachStanding, Trusted: true})

	return err
}

// DetachDisk takes the container out of the disk drive device for the
// host, out of band (DETACH DISK). A mounted volume must be dismounted
// first; an empty drive is left as it is, as DetachReel leaves one.
func (c *Context) DetachDisk(device string) error {
	physical, tape, err := c.containerDrive(device)
	if err != nil {
		return err
	}

	if tape {
		return fmt.Errorf("%s is not a disk drive", physical)
	}

	err = c.Mounts.Detach(physical)

	var empty *rms.NoMediumError
	if errors.As(err, &empty) {
		return nil
	}

	return err
}

// AttachContainer puts req's container in its drive, as the rules above
// allow, making the drive's device if there's none, and tells the
// operators. It returns the attachment, or a *ContainerError.
func (c *Context) AttachContainer(req ContainerRequest) (rms.Attachment, error) {
	device, tape, err := c.containerDrive(req.Device)
	if err != nil {
		return rms.Attachment{}, err
	}

	if req.Create && !tape {
		return rms.Attachment{}, &ContainerError{Problem: ContainerCreateDisk, Device: device}
	}

	if req.Step && !tape {
		return rms.Attachment{}, &ContainerError{Problem: ContainerStepDisk, Device: device}
	}

	opts := rms.AttachOptions{Name: req.Name, Path: req.Name, WriteLocked: req.WriteLocked, Kind: req.Kind,
		Tape: tape, Create: req.Create, Capacity: req.Capacity, Vault: req.Vault}

	if tape && opts.Capacity == 0 {
		opts.Capacity = defaultTapeCapacity()
	}
	listed := false

	if !req.Trusted {
		if err := c.mayOperate(device); err != nil {
			return rms.Attachment{}, err
		}

		list, err := c.ContainerList()
		if err != nil {
			return rms.Attachment{}, err
		}

		if list != nil {
			entry, ok := list.Lookup(req.Name)
			if !ok {
				return rms.Attachment{}, &ContainerError{Problem: ContainerNotListed, Device: device, Name: req.Name, Listed: true}
			}

			opts.Name = entry.Name
			opts.Path = entry.Path
			opts.Class = entry.Class
			listed = true
			opts.WriteLocked = opts.WriteLocked || entry.WriteLocked
		} else if c.RTL != nil {
			if st := c.RTL.HostCommandAllowed(); st != 0 {
				return rms.Attachment{}, &ContainerError{Problem: ContainerHostRefused, Device: device, Name: req.Name, Status: st}
			}
		}
	}

	// A container named by its path keeps the class the list gives it,
	// if the list has the same file.
	if !listed {
		opts.Class = c.listedClass(opts.Path)
	}

	// A host file that can't be written is a write-protected pack: the
	// drive is write-locked, not refused.
	opts.LockIfReadOnly = true

	if req.Step {
		if _, ok := rms.NextReelName(opts.Name); !ok {
			return rms.Attachment{}, &ContainerError{Problem: ContainerNoSeries, Device: device, Name: opts.Name, Listed: listed}
		}

		opts.Step = c.reelStepper(req, listed, opts.Capacity)
	}

	opts.BesideWriter = req.BesideWriter

	a, err := c.attach(device, opts)
	if err != nil {
		return rms.Attachment{}, &ContainerError{Problem: ContainerFile, Device: device, Name: opts.Name, Listed: listed, Err: err}
	}

	if c.Devices != nil {
		if _, found := c.Devices.Find(device); !found {
			c.Devices.Define(device, attachedDiskOptions(a.Blocks))
		}
	}

	switch {
	case c.RTL == nil || req.Trusted:
	case req.Kind == rms.AttachStanding:
		c.RTL.ContainerAttached(device, a.Name, a.Path, a.WriteLocked)
	default:
		c.RTL.ContainerMounted(device, a.Name, a.Path)
	}

	return a, nil
}

// attach is the mount table's Attach, with the host told of what concerns
// its locks (corevms's hostreport.go): who has a container that another
// session has attached, and a container used without a lock.
func (c *Context) attach(device string, opts rms.AttachOptions) (rms.Attachment, error) {
	a, err := c.Mounts.Attach(device, opts)
	if c.RTL == nil {
		return a, err
	}

	var busy *rms.ContainerBusyError

	switch {
	case errors.As(err, &busy):
		c.RTL.System.ReportHostLock(busy.Path, "the container cannot be attached to "+c.driveName(busy.Device))
	case err == nil && a.NoLock:
		c.RTL.System.ReportNoHostLock(a.Path)
	case err == nil && !opts.BesideWriter:
		c.RTL.System.ReportHostLockFree(a.Path)
	}

	return a, err
}

// listedClass is the class the container list gives the host file at
// path, by the file's identity, for a container attached by its path:
// the command line's, a script's ATTACH REEL, or SYSMAN's with no list.
// A list that can't be used gives none here; the attach goes on, as a
// path attach doesn't otherwise read the list.
func (c *Context) listedClass(path string) containerkind.Kind {
	list, err := containerlist.Load(c.HostRoot)
	if err != nil || list == nil {
		return containerkind.Unknown
	}

	full, err := hostpath.Expand(path)
	if err != nil {
		return containerkind.Unknown
	}

	entry, _ := list.EntryOf(full)

	return entry.Class
}

// DetachContainer takes the container out of device's drive and tells
// the operators: OPER, a drive with a container and no volume mounted.
// It returns the attachment it ended, or a *ContainerError.
func (c *Context) DetachContainer(device string) (rms.Attachment, error) {
	physical, _, err := c.containerDrive(device)
	if err != nil {
		return rms.Attachment{}, err
	}

	if err := c.mayOperate(physical); err != nil {
		return rms.Attachment{}, err
	}

	a, ok := c.Mounts.AttachmentOf(physical)
	if !ok {
		return rms.Attachment{}, &ContainerError{Problem: ContainerFile, Device: physical, Err: &rms.NoMediumError{Device: physical}}
	}

	if err := c.Mounts.Detach(physical); err != nil {
		return rms.Attachment{}, &ContainerError{Problem: ContainerFile, Device: physical, Name: a.Name, Listed: a.Name != a.Path, Err: err}
	}

	if c.RTL != nil {
		c.RTL.ContainerDetached(physical, a.Name, a.Path)
	}

	return a, nil
}

// attachedDiskOptions is the device record made for a drive a container
// of blocks is attached to: of the well-known disk type of that size,
// with its geometry and media name, or a plain disk.
func attachedDiskOptions(blocks uint32) iodev.DeviceOptions {
	opts := iodev.DeviceOptions{DevClass: iodev.DeviceClassDisk}

	if name, ok := iodev.DiskTypeForBlocks(blocks); ok {
		if known, ok := iodev.DiskTypeOptions(name); ok {
			opts = known
			opts.MediaName = name
		}
	}

	// A drive has RCT from its first mount on (diskDevChar).
	opts.DevChar = diskDevChar &^ devRCT

	return opts
}

// ContainerMessage is a refusal as a message, whatever the facility:
// Ident's message (SYSMAN's or MOUNT's, the same idents) with Args, or
// Status, a system condition shown as itself; and the lines under it,
// each whole ("-RMS-E-FNF, file not found", "-GOVAX-I-REASON, ...").
type ContainerMessage struct {
	Ident  string
	Args   []string
	Status uint32
	Lines  []string

	// reason and file are what Lines are made of: a fact in words, and
	// the host's error for a file that couldn't be opened.
	reason string
	file   error
}

// ExplainContainer is err, a refusal of AttachContainer or
// DetachContainer, as a message; false for any other error.
func (c *Context) ExplainContainer(err error) (ContainerMessage, bool) {
	var ce *ContainerError
	if !errors.As(err, &ce) {
		return ContainerMessage{}, false
	}

	node := ""
	if c.RTL != nil && c.RTL.System != nil {
		node = c.RTL.NodeName
	}

	m := ce.message(node)

	if m.reason != "" {
		m.Lines = append(m.Lines, "-GOVAX-I-REASON, "+m.reason)
	}

	if m.file != nil {
		cond := rms.FileCondition{Status: vmsdef.Symbols["RMS$_FNF"]}
		if c.ContainerSession != nil {
			cond = c.hostFileCondition(m.file, ce.Name, false)
		}

		m.Lines = append(m.Lines, strings.Split(conditionLines(cond), "\n")...)
	}

	return m, true
}

// The idents of the container messages, the same in SYSMAN's and MOUNT's
// facilities (vmsdef's sysmanmessages.go, vmserrors' codes_mount.go):
//
//	NOOPER       the facility's own
//	NOTLISTED    no container called !AS is in the container list
//	BADLIST      the container list can't be used
//	DRIVEFULL    !AS holds container !AS - use CONTAINER DETACH first
//	INUSE        container !AS is attached to !AS
//	BUSY         container !AS is in use by another govax session
//	NOTREGULAR   container !AS is not a regular file
//	NOTBLOCKS    container !AS is not a whole number of blocks
//	OPENIN       error opening !AS as input
//	NODISK       !AS is not a disk or tape drive
//	RAMDISK      !AS is a RAM disk, which holds no container
//	CREATEDISK   !AS is not a tape drive - omit /CREATE
//	NOCONTAINER  !AS holds no container
//	VOLMOUNTED   a volume is mounted on !AS - dismount it first
//	ISTAPE       container !AS is a tape reel, not a disk
//	ISDISK       container !AS is a disk, not a tape reel
//	STEPDISK     !AS is not a tape drive - omit /STEP
//	NOSERIES     container !AS has no number to step to the next reel

// message is e as a message, devices named as on node (_NODE$DUA1:,
// or _DUA1: with no node).
func (e *ContainerError) message(node string) ContainerMessage {
	dev := func(d string) string {
		if node == "" {
			return "_" + d + ":"
		}

		return "_" + node + "$" + d + ":"
	}

	name := e.Name
	if !e.Listed {
		name = rms.QuoteHost(e.Name)
	}

	switch e.Problem {
	case ContainerNoOper:
		return ContainerMessage{Ident: "NOOPER"}
	case ContainerHostRefused, ContainerBadDevice:
		return ContainerMessage{Status: e.Status}
	case ContainerBadList:
		return ContainerMessage{Ident: "BADLIST", reason: e.Reason}
	case ContainerNotListed:
		return ContainerMessage{Ident: "NOTLISTED", Args: []string{e.Name}}
	case ContainerNotDisk:
		if e.RAMDisk {
			return ContainerMessage{Ident: "RAMDISK", Args: []string{dev(e.Device)}}
		}

		return ContainerMessage{Ident: "NODISK", Args: []string{dev(e.Device)}}
	case ContainerCreateDisk:
		return ContainerMessage{Ident: "CREATEDISK", Args: []string{dev(e.Device)}}
	case ContainerStepDisk:
		return ContainerMessage{Ident: "STEPDISK", Args: []string{dev(e.Device)}}
	case ContainerNoSeries:
		return ContainerMessage{Ident: "NOSERIES", Args: []string{name}}
	}

	var (
		attached *rms.AttachedError
		inUse    *rms.InUseError
		busy     *rms.ContainerBusyError
		regular  *rms.NotRegularError
		open     *rms.ContainerOpenError
		notVol   *rms.NotVolumeError
		mounted  *rms.VolumeMountedError
		none     *rms.NoMediumError
		kind     *rms.WrongKindError
	)

	switch {
	case errors.As(e.Err, &attached):
		held := attached.Name
		if held == attached.Path {
			held = rms.QuoteHost(held)
		}

		return ContainerMessage{Ident: "DRIVEFULL", Args: []string{dev(e.Device), held}}
	case errors.As(e.Err, &inUse):
		return ContainerMessage{Ident: "INUSE", Args: []string{name, dev(inUse.Other)}}
	case errors.As(e.Err, &busy):
		return ContainerMessage{Ident: "BUSY", Args: []string{name}}
	case errors.As(e.Err, &regular):
		return ContainerMessage{Ident: "NOTREGULAR", Args: []string{name}}
	case errors.As(e.Err, &open):
		return ContainerMessage{Ident: "OPENIN", Args: []string{name}, file: open.Err}
	case errors.As(e.Err, &notVol):
		return ContainerMessage{Ident: "NOTBLOCKS", Args: []string{name}}
	case errors.As(e.Err, &mounted):
		return ContainerMessage{Ident: "VOLMOUNTED", Args: []string{dev(e.Device)}}
	case errors.As(e.Err, &none):
		return ContainerMessage{Ident: "NOCONTAINER", Args: []string{dev(e.Device)}}
	case errors.As(e.Err, &kind):
		return wrongKindMessage(kind, name)
	}

	return ContainerMessage{Status: vmsdef.Symbols["SS$_ABORT"], reason: rms.ExplainOwn(e.Err, false).Error()}
}

// wrongKindMessage is ISTAPE or ISDISK for a container attached to the
// wrong kind of drive, the container called name, with why on the line
// below: the container list's class, or what its contents showed.
func wrongKindMessage(e *rms.WrongKindError, name string) ContainerMessage {
	m := ContainerMessage{Ident: "ISDISK", Args: []string{name}}
	if e.Kind == containerkind.Tape {
		m.Ident = "ISTAPE"
	}

	switch {
	case e.Listed:
		m.reason = "the container list gives its class as " + e.Kind.String()
	case e.Evidence == containerkind.HomeBlock:
		m.reason = "it holds the home block of a Files-11 volume"
	case e.Evidence == containerkind.RawCD:
		m.reason = "it is a raw CD-ROM image"
	case e.Evidence == containerkind.TapeImage:
		m.reason = "it holds records and tape marks in the SIMH tape image format"
	}

	return m
}
