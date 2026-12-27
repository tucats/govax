package rms

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sort"
	"strings"
	"sync/atomic"

	"github.com/tucats/govax/internal/containerkind"
	"github.com/tucats/govax/internal/hostlock"
	"github.com/tucats/govax/internal/hostpath"
	"github.com/tucats/govax/internal/tapeimage"
	"github.com/tucats/ods2/diskimage"
	"github.com/tucats/ods2/ondisk"
	"github.com/tucats/ods2/volume"
)

// Containers attached to disk drives (docs/planning/PHASE-191 - containers
// and devices.md, Decision 1).
//
// On a real VAX an operator puts a disk pack in a drive, and only then
// may MOUNT find a volume there; with no pack in it the drive is empty
// (MOUNT's MEDOFL, or a request to the operator). govax's packs are
// container files on the host. An *attachment* is a container put in a
// drive: the file is opened when it is attached and held open until it
// is detached, and every mount of the drive reads and writes that same
// open file. Holding it is what makes an attachment safe: once the
// operator's check of the path has passed, renaming another file to that
// path can't change which file a later mount uses.
//
// An attachment is one of two kinds. A standing one (SYSMAN's CONTAINER
// ATTACH, the command line's --attach and --mount, the default and
// system volumes) stays until it is detached or the system ends, as a
// pack stays in its drive across a DISMOUNT. A mount's own (MOUNT
// /CONTAINER, and Mount below) goes when the volume's mount does.
//
// A container is attached to one drive at a time: the same file (by its
// identity on the host, os.SameFile, not its name) attached to a second
// drive is refused, since two volumes caching one file's blocks would
// overwrite each other's writes.
//
// Nor may two govax processes have one container while either writes it,
// for the same reason. Each attachment holds a lock on its file as long as
// it lasts (claim): an exclusive one when the drive may write, a shared one
// when it is write-locked.
//
// A container goes only in its kind of drive: a disk's in a disk drive,
// a reel in a tape drive. Attach refuses one that is plainly the other
// kind (containerkind.Identify: a Files-11 home block, or records and
// tape marks), or that the administrator's container list gives the
// other class (AttachOptions.Class), with a *WrongKindError, before
// anything can write to it: INITIALIZE of a tape drive would write its
// labels over a disk's home block.

// AttachKind is how long an attachment lasts.
type AttachKind int

const (
	// AttachStanding lasts until it is detached or the system ends.
	AttachStanding AttachKind = iota

	// AttachForMount goes when the volume mounted from it is dismounted
	// (MOUNT/CONTAINER).
	AttachForMount
)

// AttachOptions are an attachment's particulars.
type AttachOptions struct {
	// Name is the container as the operator named it: a host path, or a
	// name from containers.json. Path is the host file's path (the same
	// as Name when there is no list).
	Name, Path string

	// WriteLocked write-locks the drive: the file is opened for reading
	// only, and every mount of it is read-only.
	WriteLocked bool

	// LockIfReadOnly write-locks the drive, rather than failing, when the
	// host won't let the file be opened for writing, as a drive with a
	// write-protected pack in it is.
	LockIfReadOnly bool

	// Kind is how long the attachment lasts.
	Kind AttachKind

	// Tape says the drive is a tape drive and the container a reel, a
	// SIMH tape image (tapeattach.go): any size, opened as a
	// tapeimage.Tape. Capacity is its length in bytes of file position
	// (0 for DefaultTapeCapacity, NoTapeCapacity for none), and Create
	// makes the file, empty, when there is none (only for a reel).
	Tape     bool
	Capacity int64
	Create   bool

	// BesideWriter attaches the container write-locked with no host lock,
	// though another govax may be writing it: a second session's system
	// volume, which it can't run without (docs/planning/PHASE-207 -
	// container locking.md, Decision 5). What it reads may change under
	// it.
	BesideWriter bool

	// Class is the kind of drive the container list says the container
	// may go in (containerkind.Disk or Tape), or Unknown when no list
	// gives one.
	Class containerkind.Kind

	// Step, for a reel, is its series' stepper, called when the reel is
	// unloaded (reelstep.go); Stacked marks a reel the stepper loaded.
	Step    ReelStepper
	Stacked bool

	// Vault marks a container the vault loaded (docs/planning/PHASE-204 -
	// tape vault.md, Decision 14), which the vault may unload again to
	// load another.
	Vault bool
}

// Attachment describes one drive's container.
type Attachment struct {
	// Device is the drive's name, normalized (DUA1).
	Device string

	// Name and Path are AttachOptions'.
	Name, Path string

	// WriteLocked is set when the drive is write-locked: asked for, or
	// because the host file couldn't be opened for writing (with
	// LockIfReadOnly), or because it is a raw CD-ROM sector dump.
	WriteLocked bool

	// NoLock is set when the container is attached without a host lock
	// because its file system has none.
	NoLock bool

	// Kind is how long the attachment lasts.
	Kind AttachKind

	// Blocks is the container's size in 512-byte blocks; 0 for a reel.
	Blocks uint32

	// Tape is set for a reel in a tape drive (tapeattach.go).
	Tape bool

	// Stepping is set for a reel with a stepper, which loads the next
	// reel of its series when this one is unloaded; Stacked for a reel
	// the stepper loaded (reelstep.go).
	Stepping, Stacked bool

	// Vault is set for a container the vault loaded (AttachOptions').
	Vault bool

	// Used is set once a volume has been mounted from the container, as
	// a volume, foreign, or a tape's, since it was attached. The vault
	// keeps a reel it loaded for a request, and not yet used, for the
	// requester (corevms's vault.go).
	Used bool
}

// attachment is an Attachment with its open file.
type attachment struct {
	Attachment

	// file is the container, open since it was attached.
	file *os.File

	// lock is the host lock on file, held as long as it is open: another
	// govax's writer is kept off a container read here, and every other
	// govax off one written here. Nil for none (NoLock, BesideWriter).
	lock *hostlock.Lock

	// info is file's identity on the host, for the one-drive rule.
	info os.FileInfo

	// rawCD is set for a raw CD-ROM sector dump (2352-byte sectors).
	rawCD bool

	// written counts the blocks written to the container since it was
	// attached (BlocksWritten).
	written atomic.Uint64

	// tape is a reel's open tape image, over file; nil for a disk's
	// container.
	tape *tapeimage.Tape

	// step is a reel's stepper (reelstep.go), nil for none.
	step ReelStepper
}

// AttachedError is an attach to a drive that has a container already:
// Name and Path are the container's in the drive.
type AttachedError struct {
	Device, Name, Path string
}

func (e *AttachedError) Error() string {
	return fmt.Sprintf("rms: %s: %s is attached already", e.Device, e.Name)
}

// InUseError is a container attached to another drive already: Other is
// that drive.
type InUseError struct {
	Device, Path, Other string
}

func (e *InUseError) Error() string {
	return fmt.Sprintf("rms: attaching %s to %s: it is attached to %s", e.Path, e.Device, e.Other)
}

// ContainerBusyError is a container that another govax process has attached, for
// writing, or at all when this one would write it. Device is "" when it
// wasn't being attached (InitializeContainerWith, RepairContainer).
type ContainerBusyError struct {
	Device, Path string
}

func (e *ContainerBusyError) Error() string {
	if e.Device == "" {
		return fmt.Sprintf("rms: %s: %v", e.Path, hostlock.ErrLocked)
	}

	return fmt.Sprintf("rms: attaching %s to %s: %v", e.Path, e.Device, hostlock.ErrLocked)
}

func (e *ContainerBusyError) Unwrap() error { return hostlock.ErrLocked }

// NotRegularError is a container that isn't a regular file: a directory,
// a device, a pipe, or a socket.
type NotRegularError struct {
	Device, Path string
}

func (e *NotRegularError) Error() string {
	return fmt.Sprintf("rms: attaching %s to %s: not a regular file", e.Path, e.Device)
}

// NoMediumError is a drive with nothing attached: its medium is offline.
type NoMediumError struct {
	Device string
}

func (e *NoMediumError) Error() string {
	return fmt.Sprintf("rms: %s: no container is attached", e.Device)
}

// WrongKindError is a container attached to the wrong kind of drive:
// Kind is what it is (containerkind.Disk or Tape), the other kind from
// the drive. Listed says the container list's class said so; otherwise
// Evidence is what its contents showed.
type WrongKindError struct {
	Device, Path string
	Kind         containerkind.Kind
	Listed       bool
	Evidence     containerkind.Evidence
}

func (e *WrongKindError) Error() string {
	return fmt.Sprintf("rms: attaching %s to %s: it is a %v container", e.Path, e.Device, e.Kind)
}

// VolumeMountedError is a detach of a drive whose volume is mounted.
type VolumeMountedError struct {
	Device string
}

func (e *VolumeMountedError) Error() string {
	return fmt.Sprintf("rms: %s: a volume is mounted", e.Device)
}

// Attach opens the container o names and puts it in device's drive. It
// fails, and changes nothing, if the drive has a container or is a RAM
// disk, if the file can't be opened, isn't a regular file, isn't a whole
// number of blocks, or is attached to another drive.
func (t *MountTable) Attach(device string, o AttachOptions) (Attachment, error) {
	key := normalizeDeviceName(device)

	if have, ok := t.attached[key]; ok {
		return Attachment{}, &AttachedError{Device: key, Name: have.Name, Path: have.Path}
	}

	if _, ram := t.ramDisks[key]; ram {
		return Attachment{}, &AttachedError{Device: key, Name: "a RAM disk"}
	}

	if _, mounted := t.mounts[key]; mounted {
		return Attachment{}, &VolumeMountedError{Device: key}
	}

	if _, mounted := t.foreignDisks[key]; mounted {
		return Attachment{}, &VolumeMountedError{Device: key}
	}

	path := o.Path
	if path == "" {
		path = o.Name
	}

	// A container is named as a person writes a host path: "~/work.dsk"
	// is in the home directory (internal/hostpath), for CONTAINER
	// ATTACH, MOUNT/CONTAINER, --attach, and a script's ATTACH REEL
	// alike.
	written := path

	path, err := hostpath.Expand(written)
	if err != nil {
		return Attachment{}, &ContainerOpenError{Path: written, Device: key, Err: err}
	}

	a, err := t.openAttachment(key, path, o)
	if err != nil {
		return Attachment{}, err
	}

	if t.attached == nil {
		t.attached = map[string]*attachment{}
	}

	t.attached[key] = a

	return a.Attachment, nil
}

// openAttachment opens the container at path for device key. A path
// that isn't a regular file is refused before it is opened (opening a
// named pipe could wait for a writer forever), and again after, in case
// it was changed between the two.
//
// A reel (o.Tape) is made first, empty and owner-only, when o.Create asks
// and there is no file; one that exists is used as it is.
//
// The container is locked (claim) before anything else is read from it or
// written to it, and any later refusal lets the lock go.
func (t *MountTable) openAttachment(key, path string, o AttachOptions) (*attachment, error) {
	if o.Create {
		if !o.Tape {
			return nil, &ContainerOpenError{Path: path, Device: key, Err: errCreateDisk}
		}

		if err := createOwnerOnly(path); err != nil {
			return nil, &ContainerOpenError{Path: path, Device: key, Err: err}
		}
	}

	before, err := os.Stat(path)
	if err != nil {
		return nil, &ContainerOpenError{Path: path, Device: key, Err: err}
	}

	if !before.Mode().IsRegular() {
		return nil, &NotRegularError{Device: key, Path: path}
	}

	locked := o.WriteLocked || o.BesideWriter

	f, err := openContainerFile(path, !locked)
	if err != nil && !locked && o.LockIfReadOnly && errors.Is(err, fs.ErrPermission) {
		locked = true
		f, err = openContainerFile(path, false)
	}

	if err != nil {
		return nil, &ContainerOpenError{Path: path, Device: key, Err: err}
	}

	info, err := f.Stat()
	if err != nil {
		_ = f.Close()

		return nil, &ContainerOpenError{Path: path, Device: key, Err: &fs.PathError{Op: "stat", Path: path, Err: err}}
	}

	if !info.Mode().IsRegular() || !os.SameFile(before, info) {
		_ = f.Close()

		return nil, &NotRegularError{Device: key, Path: path}
	}

	if err := checkKind(key, path, o, f, info.Size()); err != nil {
		_ = f.Close()

		return nil, err
	}

	a := &attachment{file: f, info: info}
	size := info.Size()

	// A raw CD-ROM dump is read-only: ods2 can't write one.
	if !o.Tape && size > 0 && containerkind.IsRawCD(f, size) {
		a.rawCD = true
		locked = true
	}

	if err := t.claim(a, key, path, o, locked); err != nil {
		_ = f.Close()

		return nil, err
	}

	// A reel has no blocks to count (tapeattach.go).
	if o.Tape {
		return openTapeAttachment(key, path, o, a, locked)
	}

	switch {
	case size <= 0:
		_ = a.close()

		return nil, &NotVolumeError{Path: path, Device: key, Err: errors.New("the file is empty")}
	case a.rawCD:
		a.Blocks = uint32(size/rawCDSectorSize) * rawCDBlocksPerSector
	case size%diskimage.BlockSize != 0:
		_ = a.close()

		return nil, &NotVolumeError{Path: path, Device: key,
			Err: fmt.Errorf("%d bytes is not a whole number of %d-byte blocks", size, diskimage.BlockSize)}
	case containerkind.HasSimhFooter(f, size):
		// simh's block of metadata after the disk's last block is no
		// block of the disk's, and is never written.
		a.Blocks = uint32(size/diskimage.BlockSize) - 1
	default:
		a.Blocks = uint32(size / diskimage.BlockSize)
	}

	a.Device = key
	a.Name = o.Name
	a.Path = path
	a.WriteLocked = locked
	a.Kind = o.Kind
	a.Vault = o.Vault

	if a.Name == "" {
		a.Name = path
	}

	return a, nil
}

// claim takes the container a, just opened for device key, for this mount
// table: refused with an *InUseError if another of its drives has the
// file, which is asked first because it can name the drive, and with a
// *ContainerBusyError if another govax process has it. The lock is the host's, on
// the file itself: shared for a write-locked drive, so that many sessions
// may read a container, and exclusive for one that may be written.
func (t *MountTable) claim(a *attachment, key, path string, o AttachOptions, readOnly bool) error {
	for _, other := range t.attached {
		if os.SameFile(a.info, other.info) {
			return &InUseError{Device: key, Path: path, Other: other.Device}
		}
	}

	if o.BesideWriter {
		return nil
	}

	mode := hostlock.Exclusive
	if readOnly {
		mode = hostlock.Shared
	}

	lock, err := hostlock.TryLockFile(a.file, path, mode)

	switch {
	case err == nil:
		a.lock = lock
	case errors.Is(err, hostlock.ErrLocked):
		return &ContainerBusyError{Device: key, Path: path}
	case hostlock.Unsupported(err):
		a.NoLock = true
	default:
		return &ContainerOpenError{Path: path, Device: key, Err: err}
	}

	return nil
}

// close lets the container go: its lock first, then its file (hostlock's
// Lock.Close says why).
func (a *attachment) close() error {
	return errors.Join(a.lock.Close(), a.file.Close())
}

// checkKind refuses the container f, of size bytes, at path for device
// key, when the container list's class (o.Class) or its contents say it
// is the other kind from the drive: a *WrongKindError. A container that
// Identify can't place, and no class names, is let through.
func checkKind(key, path string, o AttachOptions, f *os.File, size int64) error {
	drive := containerkind.Disk
	if o.Tape {
		drive = containerkind.Tape
	}

	if o.Class != containerkind.Unknown && o.Class != drive {
		return &WrongKindError{Device: key, Path: path, Kind: o.Class, Listed: true}
	}

	kind, evidence := containerkind.Identify(f, size)
	if kind != containerkind.Unknown && kind != drive {
		return &WrongKindError{Device: key, Path: path, Kind: kind, Evidence: evidence}
	}

	return nil
}

// Detach takes device's container out of its drive and closes it. It
// fails for a drive with nothing attached, or whose volume is mounted.
func (t *MountTable) Detach(device string) error {
	key := normalizeDeviceName(device)

	a, ok := t.attached[key]
	if !ok {
		return &NoMediumError{Device: key}
	}

	if _, mounted := t.mounts[key]; mounted {
		return &VolumeMountedError{Device: key}
	}

	if _, mounted := t.foreignDisks[key]; mounted {
		return &VolumeMountedError{Device: key}
	}

	t.removeAttachment(key, a)

	if err := a.close(); err != nil {
		return fmt.Errorf("rms: detaching %s: %w", key, err)
	}

	return nil
}

// AttachmentOf is device's attachment, and whether it has one.
func (t *MountTable) AttachmentOf(device string) (Attachment, bool) {
	a, ok := t.attached[normalizeDeviceName(device)]
	if !ok {
		return Attachment{}, false
	}

	return a.Attachment, true
}

// Attachments are the attachments, in device order; with prefix given,
// only the drives whose names start with it (DUA, DUA1), any case, a
// colon or a leading underscore ignored.
func (t *MountTable) Attachments(prefix string) []Attachment {
	prefix = strings.TrimSuffix(strings.ToUpper(strings.TrimPrefix(prefix, "_")), ":")
	if i := strings.LastIndexByte(prefix, '$'); i >= 0 {
		prefix = prefix[i+1:]
	}

	list := make([]Attachment, 0, len(t.attached))

	for key, a := range t.attached {
		if strings.HasPrefix(key, prefix) {
			list = append(list, a.Attachment)
		}
	}

	sort.Slice(list, func(i, j int) bool { return list[i].Device < list[j].Device })

	return list
}

// AttachedTo is the drive the container at path is attached to, by the
// file's identity, and whether it is attached anywhere.
func (t *MountTable) AttachedTo(path string) (string, bool) {
	info, err := os.Stat(path)
	if err != nil {
		return "", false
	}

	for key, a := range t.attached {
		if os.SameFile(info, a.info) {
			return key, true
		}
	}

	return "", false
}

// MountAttached mounts the volume in device's drive: writable unless
// asked not to be or the drive is write-locked. It fails with a
// *NoMediumError for a drive with nothing attached.
func (t *MountTable) MountAttached(device string, writable bool) error {
	key := normalizeDeviceName(device)

	if _, already := t.mounts[key]; already {
		return fmt.Errorf("rms: %s: already mounted", key)
	}

	a, ok := t.attached[key]
	if !ok {
		return &NoMediumError{Device: key}
	}

	if a.tape != nil {
		return &NotVolumeError{Path: a.Path, Device: key, Err: errTapeNotVolume}
	}

	if a.WriteLocked {
		writable = false
	}

	if err := t.mountContainer(key, a.container(writable), writable); err != nil {
		return &NotVolumeError{Path: a.Path, Device: key, Err: err}
	}

	t.mounts[key].path = a.Path

	return nil
}

// markUsed records that a volume has been mounted from the drive key's
// container (Attachment's Used).
func (t *MountTable) markUsed(key string) {
	if a, ok := t.attached[key]; ok {
		a.Used = true
	}
}

// endMount is what a dismount of device leaves its attachment: a
// mount's own attachment goes with it.
func (t *MountTable) endMount(key string) error {
	a, ok := t.attached[key]
	if !ok || a.Kind != AttachForMount {
		return nil
	}

	t.removeAttachment(key, a)

	if err := a.close(); err != nil {
		return fmt.Errorf("rms: dismounting %s: closing the container: %w", key, err)
	}

	return nil
}

// DetachAll closes every attachment whose volume isn't mounted, as the
// system ends (after DismountAll).
func (t *MountTable) DetachAll() error {
	var errs []error

	for key, a := range t.attached {
		if _, mounted := t.mounts[key]; mounted {
			continue
		}

		t.removeAttachment(key, a)

		if err := a.close(); err != nil {
			errs = append(errs, fmt.Errorf("rms: detaching %s: %w", key, err))
		}
	}

	return errors.Join(errs...)
}

// The container a mount reads: the attachment's open file, as ods2's
// diskimage reads a container by its path. Closing it closes nothing,
// since the attachment owns the file.

const (
	rawCDSectorSize      = 2352 // a raw CD-ROM sector, its framing included
	rawCDDataOffset      = 16   // the sync pattern (12 bytes) and the header (4)
	rawCDBlocksPerSector = 4    // 2048 bytes of data, four 512-byte blocks
)

// heldImage is a read-only container over an attachment's file.
type heldImage struct {
	a *attachment
}

func (h heldImage) Blocks() uint32 { return h.a.Blocks }

func (h heldImage) Close() error { return nil }

func (h heldImage) ReadBlock(lbn uint32, buf []byte) error {
	if lbn >= h.a.Blocks {
		return diskimage.ErrBlockOutOfRange
	}

	if len(buf) < diskimage.BlockSize {
		return diskimage.ErrBufferTooSmall
	}

	offset := int64(lbn) * diskimage.BlockSize
	if h.a.rawCD {
		sector := int64(lbn / rawCDBlocksPerSector)
		offset = sector*rawCDSectorSize + rawCDDataOffset + int64(lbn%rawCDBlocksPerSector)*diskimage.BlockSize
	}

	_, err := h.a.file.ReadAt(buf[:diskimage.BlockSize], offset)

	return err
}

// writableHeldImage is a heldImage that may be written: a separate type,
// since ods2 decides whether a volume may be written by whether its
// container has WriteBlock.
type writableHeldImage struct {
	heldImage
}

func (h writableHeldImage) WriteBlock(lbn uint32, buf []byte) error {
	if lbn >= h.a.Blocks {
		return diskimage.ErrBlockOutOfRange
	}

	if len(buf) < diskimage.BlockSize {
		return diskimage.ErrBufferTooSmall
	}

	_, err := h.a.file.WriteAt(buf[:diskimage.BlockSize], int64(lbn)*diskimage.BlockSize)
	if err == nil {
		h.a.written.Add(1)
	}

	return err
}

// BlocksWritten is how many blocks have been written to the containers
// in device's drive since the mount table was made, every write counted
// (a file's data, its header, the directories, the bitmaps, the home
// block), those of containers since taken out of the drive too, and
// whether the drive has had a container. govax asks, as a session ends,
// whether anything wrote to the system volume after its refresh
// (internal/dclcmd's sysstamp.go), when the volume has been dismounted
// and its container may have left the drive.
func (t *MountTable) BlocksWritten(device string) (uint64, bool) {
	key := normalizeDeviceName(device)
	n, had := t.retiredWrites[key]

	if a, ok := t.attached[key]; ok {
		return n + a.written.Load(), true
	}

	return n, had
}

// removeAttachment takes a, attached to the drive key, out of the table,
// its block writes kept in retiredWrites (BlocksWritten).
func (t *MountTable) removeAttachment(key string, a *attachment) {
	if t.retiredWrites == nil {
		t.retiredWrites = map[string]uint64{}
	}

	t.retiredWrites[key] += a.written.Load()

	delete(t.attached, key)
}

// container is the attachment as a container for a mount.
func (a *attachment) container(writable bool) diskimage.Container {
	if writable && !a.WriteLocked {
		return writableHeldImage{heldImage{a}}
	}

	return heldImage{a}
}

// AttachedLabel is the volume label in device's drive, read from the
// home block of the attached container (LBN 1) whether or not the
// volume is mounted, its trailing blanks trimmed; and whether a drive
// with a container has a home block there to read.
func (t *MountTable) AttachedLabel(device string) (string, bool) {
	id, ok := t.AttachedIdentity(device)

	return strings.TrimRight(id.Label, " "), ok
}

// VolumeIdentity is what a volume's home block says of it: its label,
// its owner's name, and its format, each blank-padded to 12 characters
// as MOUNT's VOLIDENT shows them, and the owner's UIC (group<<16 |
// member), whom MOUNT lets use what VOLPRO allows.
type VolumeIdentity struct {
	Label, Owner, Format string
	OwnerUIC             uint32
}

// AttachedIdentity is the identity of the volume in device's drive, read
// from its home block whether or not the volume is mounted; false for an
// empty drive, or one whose container has no home block at LBN 1.
func (t *MountTable) AttachedIdentity(device string) (VolumeIdentity, bool) {
	a, ok := t.attached[normalizeDeviceName(device)]
	if !ok || a.Blocks < 2 {
		return VolumeIdentity{}, false
	}

	buf := make([]byte, diskimage.BlockSize)
	if err := (heldImage{a}).ReadBlock(1, buf); err != nil {
		return VolumeIdentity{}, false
	}

	home, err := ondisk.DecodeHomeBlock(buf)
	if err != nil {
		return VolumeIdentity{}, false
	}

	pad := func(s string) string { return fmt.Sprintf("%-12.12s", s) }

	return VolumeIdentity{
		Label:    pad(home.VolumeName),
		Owner:    pad(home.OwnerName),
		Format:   pad(home.Format),
		OwnerUIC: uint32(home.VolumeOwner.Group)<<16 | uint32(home.VolumeOwner.Member),
	}, true
}

// MountAttachedAs is MountAttached, for the volume's kind and owner o, as
// MountAs is Mount.
func (t *MountTable) MountAttachedAs(device string, writable bool, o Ownership) error {
	kept, err := checkOwnership(o)
	if err != nil {
		return fmt.Errorf("rms: mounting %s: %w", normalizeDeviceName(device), err)
	}

	if err := t.MountAttached(device, writable); err != nil {
		return err
	}

	t.mounts[normalizeDeviceName(device)].owner = kept

	return nil
}

// SetMountName records name, the logical name MOUNT's third parameter
// defined for the volume on device, for job (0 for a system or group
// volume's own mount), so that its DISMOUNT can delete it; "" forgets it.
func (t *MountTable) SetMountName(device string, job uint32, name string) {
	entry, ok := t.mounts[normalizeDeviceName(device)]
	if !ok {
		return
	}

	if name == "" {
		delete(entry.names, job)

		return
	}

	if entry.names == nil {
		entry.names = map[uint32]string{}
	}

	entry.names[job] = name
}

// MountName is the logical name MOUNT defined for job's mount of the
// volume on device (0, a system or group volume's own), and whether there
// is one.
func (t *MountTable) MountName(device string, job uint32) (string, bool) {
	entry, ok := t.mounts[normalizeDeviceName(device)]
	if !ok {
		return "", false
	}

	name, ok := entry.names[job]

	return name, ok
}

// ErrDriveWriteLocked is InitializeAttached's refusal of a write-locked
// drive.
var ErrDriveWriteLocked = errors.New("the drive is write-locked")

// InitializeAttached writes a new, empty volume labeled label, owned by
// owner (group<<16 | member), over the container attached to device's
// drive, with INITIALIZE's defaults: InitializeAttachedWith with only
// the label and the owner.
func (t *MountTable) InitializeAttached(device, label string, owner uint32) error {
	return t.InitializeAttachedWith(device, DiskInit{Label: label, Owner: owner})
}

// DiskInit is a disk volume's parameters, INITIALIZE's qualifiers for a
// disk (docs/planning/PHASE-202 - image and incremental backup.md,
// subtask 16). A zero field takes INITIALIZE's default.
type DiskInit struct {
	Label     string
	Owner     uint32 // group<<16 | member
	OwnerName string // /USER_NAME

	VolumeProtection uint16 // /PROTECTION, the mask as the home block keeps it
	FileProtection   uint16 // /FILE_PROTECTION

	ClusterSize uint16 // /CLUSTER_SIZE
	MaxFiles    uint32 // /MAXIMUM_FILES
	Headers     uint32 // /HEADERS
	Directories uint32 // /DIRECTORIES
	Extension   uint16 // /EXTENSION
	Windows     uint8  // /WINDOWS

	// Index is /INDEX: volume.IndexMiddle (the default), IndexBeginning,
	// IndexEnd, or IndexAtLBN at IndexLBN.
	Index    volume.IndexPosition
	IndexLBN uint32

	// Characteristics are the home block's ondisk.Vch* bits: /DATA_CHECK,
	// /ERASE, /NOHIGHWATER.
	Characteristics uint16

	// Erase is /ERASE's data security erase: every block of the drive
	// written with zeros before the volume is.
	Erase bool
}

// InitializeAttachedWith writes a new, empty volume with the parameters
// in, over the container attached to device's drive, which keeps its
// size: VMS's INITIALIZE device label (docs/planning/PHASE-191 -
// containers and devices.md, Decision 16). The volume is written through
// the attachment's own open file, so a host path renamed or replaced
// since the attach changes nothing. It fails with a *NoMediumError for an
// empty drive, ErrMounted for a drive with a volume mounted, and
// ErrDriveWriteLocked for a write-locked one.
func (t *MountTable) InitializeAttachedWith(device string, in DiskInit) error {
	key := normalizeDeviceName(device)

	a, ok := t.attached[key]
	if !ok {
		return &NoMediumError{Device: key}
	}

	if _, mounted := t.mounts[key]; mounted {
		return ErrMounted
	}

	if a.tape != nil {
		return &NotVolumeError{Path: a.Path, Device: key, Err: errTapeNotVolume}
	}

	if a.WriteLocked {
		return ErrDriveWriteLocked
	}

	image := writableHeldImage{heldImage{a}}

	if in.Erase {
		if err := eraseBlocks(image); err != nil {
			return fmt.Errorf("rms: erasing %s: %w", key, err)
		}
	}

	opts := volume.InitializeOptions{
		Label:                 in.Label,
		Owner:                 ondisk.Uic{Group: uint16(in.Owner >> 16), Member: uint16(in.Owner)},
		OwnerName:             in.OwnerName,
		VolumeProtection:      in.VolumeProtection,
		FileProtection:        in.FileProtection,
		ClusterSize:           in.ClusterSize,
		MaxFiles:              in.MaxFiles,
		Headers:               in.Headers,
		Directories:           in.Directories,
		Extension:             in.Extension,
		WindowSize:            in.Windows,
		Index:                 in.Index,
		IndexLBN:              in.IndexLBN,
		VolumeCharacteristics: in.Characteristics,
		Clock:                 t.volumeClock(),
	}

	if err := volume.Initialize(image, opts); err != nil {
		return fmt.Errorf("rms: initializing %s: %w", key, err)
	}

	return nil
}

// eraseBlocks writes zeros over every block of image: INITIALIZE/ERASE's
// data security erase of a disk.
func eraseBlocks(image writableHeldImage) error {
	zero := make([]byte, ondisk.BlockSize)

	for lbn := range image.Blocks() {
		if err := image.WriteBlock(lbn, zero); err != nil {
			return err
		}
	}

	return nil
}
