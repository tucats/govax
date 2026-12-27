package rms

import (
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"github.com/tucats/govax/internal/hfs"
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/ods2/diskimage"
	"github.com/tucats/ods2/filespec"
	"github.com/tucats/ods2/ondisk"
	"github.com/tucats/ods2/volume"
)

// mountedVolume is what MountTable remembers about one device that
// currently has a container mounted on it.
type mountedVolume struct {
	Volume *volume.Volume

	// profile is the volume's security profile from SECURITY.SYS, read
	// at the mount and kept as SetVolumeProfile writes it; hasProfile
	// says there is one (setvolume.go).
	profile    ondisk.VolumeProfile
	hasProfile bool

	// state is what SET VOLUME sets of the mount rather than the volume
	// (setvolume.go's VolumeState), gone at the dismount.
	state VolumeState

	// label is the label SET VOLUME/LABEL gave the volume while it's
	// mounted, "" if none: what SHOW DEVICE and $GETDVI's VOLNAM show
	// (CurrentLabel). The mount keeps the label it began with in the
	// device's home block, for its DISK$ name and record locks.
	label string

	// Writable records how this volume was mounted (Mount's own writable
	// argument), so a later SYS$CREATE/SYS$PUT handler can reject a write
	// attempt against a read-only mount with a clear RMS-level error (see
	// Writable's own doc comment) instead of failing confusingly partway
	// through, deep inside an ods2 call.
	Writable bool

	// doomed holds the temporary files (ACPCreate's Temporary) marked
	// for deletion, with their directory entries, while accessed: both
	// go when the last access ends (acpdelete.go). Which files are
	// accessed, by the ACP or RMS, ods2 knows (volume.Access); a file
	// deleted while accessed is marked for delete there. It starts nil,
	// and goes with the volume at DISMOUNT.
	doomed map[FileID]*acpEntry

	// openers is the RMS opens of each open file, by file ID, for
	// RMS's arbitration (sharing.go).
	openers map[FileID][]*opener

	// pageFiles counts the page files open on the volume (pagefile.go):
	// files DISMOUNT reports apart from users' (FilesOpenError).
	pageFiles int

	// hold is closed when the volume is dismounted (Hold): the host lock
	// on the system volume's container (internal/hostlock), so that a
	// later session can mount it for writing.
	hold io.Closer

	// memory is set for a RAM disk's volume (ramdisk.go): its container
	// is a view of an image the device keeps, which DISMOUNT closes
	// without freeing.
	memory bool

	// owner is how the volume was mounted and by whom (mountkind.go): its
	// zero value is a system volume, which Mount and MountMemory make.
	owner Ownership

	// path is the container file's host path as Mount was given it, ""
	// for a RAM disk (ContainerPath).
	path string

	// quotas is the volume's quota file while its disk quotas are on
	// (quota.go), held open by the mount; nil while they're off.
	quotas *volume.QuotaFile

	// allocLocked is set while the volume is locked against allocation
	// (volumelock.go): its keeper refuses processes' creates and extends.
	allocLocked bool

	// names are the logical names MOUNT's third parameter defined for
	// the volume, by job (0 for a system or group volume's own mount):
	// attach.go's SetMountName.
	names map[uint32]string

	// marked is set for a volume marked for dismount (marked.go): its
	// mounts are gone, but files are still open on it. markDone is what
	// its dismount, at the last file's close, does next.
	marked   bool
	markDone func()

	// markNoUnload says the dismount that marked the volume asked that
	// the volume not be unloaded (DMT$M_NOUNLOAD), which SHOW
	// DEVICE/FULL tells (MarkedNoUnload).
	markNoUnload bool
}

// MountTable tracks which VAX device names currently have an ODS-2 volume
// mounted on them: the Go state behind DCL's MOUNT and DISMOUNT
// (internal/dclcmd) and what this package's SYS$CREATE/SYS$OPEN handlers
// consult to turn a device name like "DUA0:" into a real, usable
// *volume.Volume from the sibling github.com/tucats/ods2 module.
//
// # Why this exists, for a reader new to VMS
//
// Real VMS never lets a program open a file by just naming a host path.
// Every file spec starts with a *device name* ("DUA0:[FOO]BAR.DAT;1"),
// and before anything can be done with a file on that device, an operator
// (or, here, a test, or a govax console session) has to MOUNT a physical
// disk (or, for this emulator, a container file standing in for one) on
// that device name. MountTable is exactly that: a map from device name to
// "which mounted volume, if any, currently backs it".
//
// A MountTable is system state: every VAX process sees the same mounted
// volumes (internal/corevms.System holds it;
// docs/planning/PHASE-43 - processes.md). It has no concurrency protection of
// its own (a mutex, for example), and needs none: govax runs all its processes
// on one engine, in one goroutine, switching between them only between
// instructions, so two processes never call Mount/Dismount at the same time.
// This matches every other shared table this project already has (internal/io's
// DeviceTable and internal/lnm's Database are likewise unsynchronized plain Go
// maps).
type MountTable struct {
	// Clock, if set, is the system's time in VMS's 100-nanosecond units,
	// which dates the labels of the tape files RMS and the utilities
	// write (tapeToday); else the host's clock does.
	Clock func() uint64

	// mounts is keyed by normalized device name (see normalizeDeviceName)
	// so that "DUA0", "DUA0:", and "dua0:" all name the same entry.
	mounts map[string]*mountedVolume

	// system is the device the system volume is mounted on (SetSystem),
	// normalized, or "" (docs/planning/PHASE-87 - system volume.md).
	system string

	// ramDisks is the RAM disks, by normalized device name, mounted or
	// not (ramdisk.go). It outlives each mount, as a RAM disk's contents
	// do; nil until the first is defined.
	ramDisks map[string]*ramDisk

	// hostOpeners is the system's host files with openers (internal/hfs's
	// sharing.go): HFSRTL's and EXE$OPEN's opens, the commands' reads and
	// writes, DCL's OPEN, and the holds for update (updatehold.go). It is
	// here, with the volumes' openers, since every process's session
	// shares the mount table.
	hostOpeners hfs.Openers

	// attached is the containers in the drives, by normalized device
	// name (attach.go): nil until the first is attached.
	attached map[string]*attachment

	// retiredWrites is, by normalized device name, the blocks written to
	// containers that have since left the drive (BlocksWritten): nil until
	// the first leaves.
	retiredWrites map[string]uint64

	// dismountHold reports whether something outside the volume's open
	// files keeps a volume marked for dismount mounted (marked.go's
	// SetDismountHold); nil for nothing.
	dismountHold func(device string) bool

	// tapeUnits is the tape drives' units, by normalized device name
	// (tapeunit.go): nil until the first is asked for.
	tapeUnits map[string]*TapeUnit

	// tapeMounts is the mounted tapes, foreign and labeled, by normalized device name
	// (tapemount.go): nil until the first.
	tapeMounts map[string]*TapeMount

	// foreignDisks is the disks mounted foreign, by normalized device
	// name (foreigndisk.go): nil until the first.
	foreignDisks map[string]*ForeignDisk
}

// HostOpeners is the system's table of host file openers, nil for a nil
// table.
func (t *MountTable) HostOpeners() *hfs.Openers {
	if t == nil {
		return nil
	}

	return &t.hostOpeners
}

// SetSystem records that the volume mounted on device is the system
// volume, which DISMOUNT refuses to dismount. It is forgotten when the
// volume is dismounted.
func (t *MountTable) SetSystem(device string) {
	t.system = normalizeDeviceName(device)
}

// System returns the device the system volume is mounted on, without a
// colon ("DUA0"), or "" if there is none.
func (t *MountTable) System() string {
	return t.system
}

// IsSystem reports whether device is the system volume's.
func (t *MountTable) IsSystem(device string) bool {
	return t.system != "" && normalizeDeviceName(device) == t.system
}

// Hold gives the volume mounted on device something to close when it is
// dismounted, after the volume itself: the host lock on its container. It
// fails if nothing is mounted there.
func (t *MountTable) Hold(device string, c io.Closer) error {
	entry, ok := t.mounts[normalizeDeviceName(device)]
	if !ok {
		return fmt.Errorf("rms: %s: not mounted", normalizeDeviceName(device))
	}

	entry.hold = c

	return nil
}

// NewMountTable returns an empty MountTable, with nothing mounted yet.
func NewMountTable() *MountTable {
	return &MountTable{mounts: map[string]*mountedVolume{}}
}

// normalizeDeviceName upper-cases name and strips one trailing ':' and
// the leading '_' that marks a physical device name, so that "DUA0",
// "DUA0:", "_DUA0:", and "dua0:", all ways to write the same VMS device
// name, produce the same map key. It also drops a node's or allocation
// class's prefix ("_GOVAX$DUA0:", as $GETDVI's FULLDEVNAM and NAM$T_DVI
// write a device's name, or "$1$DUA0:"): a physical device's own name
// (controller and unit) never has a '$' in it, so everything up to the
// last one is the prefix.
//
// internal/io's DeviceTable has a helper doing the same; this package
// doesn't import internal/io (the mount table is lower than the device
// table), so it keeps its own.
func normalizeDeviceName(name string) string {
	name = strings.ToUpper(strings.TrimPrefix(strings.TrimSuffix(name, ":"), "_"))

	if i := strings.LastIndexByte(name, '$'); i >= 0 && i < len(name)-1 {
		name = name[i+1:]
	}

	return name
}

// Mount opens the container file at path and mounts it as an ODS-2 volume
// on device — the Go equivalent of real VMS's MOUNT command, in its
// simplest single-disk form (docs/planning/PHASE-22 - ODS2.md's grammar section
// covers what govax's own console MOUNT command exposes on top of this).
//
// writable selects which of ods2's two container-opening functions is
// used: diskimage.OpenWritable, so this package's SYS$CREATE/SYS$PUT
// handlers can actually write records to the volume, or the read-only
// diskimage.Open. Passing writable=false when nothing will ever write to
// the volume isn't just a safety nicety — it's also the only way to
// mount a container ods2 can't write to at all, such as a raw CD-ROM
// sector dump (see diskimage.WritableContainer's own doc comment in the
// sibling ods2 module for why).
//
// Mount fails if device already has a container mounted on it — matching
// real VMS, where MOUNT-ing an already-mounted device is an error, not an
// implicit re-mount. Call Dismount first if you want to swap containers.
func (t *MountTable) Mount(device, path string, writable bool) error {
	key := normalizeDeviceName(device)

	if _, already := t.mounts[key]; already {
		return fmt.Errorf("rms: %s: already mounted", key)
	}

	// A drive with this container in it already mounts it; one with
	// another refuses (attach.go).
	if a, ok := t.attached[key]; ok {
		if info, err := os.Stat(path); err != nil || !os.SameFile(info, a.info) {
			return &AttachedError{Device: key, Name: a.Name, Path: a.Path}
		}

		return t.MountAttached(key, writable)
	}

	// Otherwise the container is attached for this mount, and goes with
	// it.
	if _, err := t.Attach(key, AttachOptions{Name: path, Path: path, WriteLocked: !writable, Kind: AttachForMount}); err != nil {
		return err
	}

	if err := t.MountAttached(key, writable); err != nil {
		_ = t.Detach(key)

		return err
	}

	return nil
}

// ContainerOpenError is a container file Mount couldn't open: Path, as
// MOUNT was given it, Device, the device it was to be mounted on, and Err,
// the host's error (an *fs.PathError), which says why: hfs.Status reads it
// as RMS's condition.
type ContainerOpenError struct {
	Path, Device string
	Err          error
}

func (e *ContainerOpenError) Error() string {
	return fmt.Sprintf("rms: mounting %s on %s: %v", e.Path, e.Device, e.Err)
}

func (e *ContainerOpenError) Unwrap() error { return e.Err }

// NotVolumeError is a container file Mount opened that holds no ODS-2
// volume: its size isn't a whole number of 512-byte blocks, or it has no
// home block ods2 can mount. Err is the reason, in words.
type NotVolumeError struct {
	Path, Device string
	Err          error
}

func (e *NotVolumeError) Error() string {
	return fmt.Sprintf("rms: mounting %s on %s: %v", e.Path, e.Device, e.Err)
}

func (e *NotVolumeError) Unwrap() error { return e.Err }

// mountContainer mounts the ODS-2 volume on container on the device whose
// normalized name is key: Mount's work once its container file is open,
// and MountMemory's with a view of a RAM disk. If the mount fails the
// container is closed, and ods2's error returned for the caller to
// wrap.
func (t *MountTable) mountContainer(key string, container diskimage.Container, writable bool) error {
	vol, err := volume.Mount(container)
	if err != nil {
		// volume.Mount failed after the container was already
		// successfully opened, so it's this call's job to close it again
		// — otherwise the open file handle would simply leak.
		_ = container.Close()

		return err
	}

	// The volume dates what is written on it by the system's time
	// (volclock.go).
	vol.SetClock(t.volumeClock())

	entry := &mountedVolume{Volume: vol, Writable: writable, state: VolumeState{MountVerification: true}}
	t.mounts[key] = entry
	t.markUsed(key)

	// VMS reads the volume's security profile when it mounts it
	// (setvolume.go).
	entry.readVolumeProfile()

	// A volume with a quota file has its quotas on (quota.go).
	entry.startQuotas()

	return nil
}

// Dismount flushes and closes device's mounted volume and forgets it, so
// that a later Mount can attach a different container to the same device
// name. The actual flush-pending-writes-then-close-the-container work is
// entirely volume.Volume.Dismount's own job (see its doc comment in the
// sibling ods2 module); this method's only added responsibility is
// forgetting the MountTable entry afterward.
//
// Dismount fails if device has nothing mounted on it, and, with a
// *FilesOpenError (which wraps ErrFilesOpen), if a process has files on
// it open (Phase 47: a process stopped by the console may still have
// them, and closing the container under it would lose its later writes)
// or the page file is on it (Phase 64); DismountAll goes ahead anyway.
func (t *MountTable) Dismount(device string) error {
	return t.dismount(device, false)
}

// ErrFilesOpen is the error Dismount wraps for a volume with files open.
var ErrFilesOpen = errors.New("files are open on the volume")

// FilesOpenError is Dismount's error for a volume with files open: how
// many are page files (on VMS, swap and page files installed on the
// volume) and how many are any other file, a user's. It wraps
// ErrFilesOpen.
type FilesOpenError struct {
	// Device is the volume's device name, without its colon.
	Device string

	// PageFiles is how many of the open files are page files.
	PageFiles int

	// UserFiles is how many are any other file.
	UserFiles int
}

func (e *FilesOpenError) Error() string {
	return fmt.Sprintf("rms: %s: %d %v", e.Device, e.PageFiles+e.UserFiles, ErrFilesOpen)
}

func (e *FilesOpenError) Unwrap() error { return ErrFilesOpen }

// dismount is Dismount, going ahead with files open if force.
func (t *MountTable) dismount(device string, force bool) error {
	key := normalizeDeviceName(device)

	entry, ok := t.mounts[key]
	if !ok {
		return fmt.Errorf("rms: %s: not mounted", key)
	}

	if open := t.filesOpen(key, entry); open != nil && !force {
		return open
	}

	if err := entry.closeQuotas(); err != nil {
		return fmt.Errorf("rms: dismounting %s: closing the quota file: %w", key, err)
	}

	if err := entry.Volume.Dismount(); err != nil {
		return fmt.Errorf("rms: dismounting %s: %w", key, err)
	}

	delete(t.mounts, key)
	forgetVolumeACL(entry.Volume)

	if key == t.system {
		t.system = ""
	}

	// The container is closed, so its lock can go.
	if entry.hold != nil {
		if err := entry.hold.Close(); err != nil {
			return fmt.Errorf("rms: dismounting %s: %w", key, err)
		}
	}

	// A mount's own attachment goes with it (attach.go).
	return t.endMount(key)
}

// DismountAll dismounts every mounted volume, in device-name order, so
// that each one's pending writes (its cached allocation bitmaps above
// all) reach its container. govax calls it as a session ends: a volume
// left mounted would otherwise lose them, leaving files whose headers
// its bitmaps don't account for. It goes on past a failure and returns
// every failure. A volume with files open is dismounted too (ods2 writes
// their headers first), as the session is ending.
func (t *MountTable) DismountAll() error {
	devices := make([]string, 0, len(t.mounts))
	for key := range t.mounts {
		devices = append(devices, key)
	}

	sort.Strings(devices)

	var errs []error

	for _, device := range devices {
		if err := t.dismount(device, true); err != nil {
			errs = append(errs, err)
		}
	}

	// The session is ending: the drives' containers are closed too.
	if err := t.DetachAll(); err != nil {
		errs = append(errs, err)
	}

	return errors.Join(errs...)
}

// Lookup returns the *volume.Volume currently mounted on device, and
// whether one is. This is what this package's SYS$CREATE/SYS$OPEN
// handlers (added in a later docs/planning/PHASE-22 - ODS2.md subtask) call once
// they've parsed a file spec's device name out of a FAB, to turn that name into
// the real volume to operate on.
func (t *MountTable) Lookup(device string) (*volume.Volume, bool) {
	entry, ok := t.mounts[normalizeDeviceName(device)]
	if !ok {
		return nil, false
	}

	return entry.Volume, true
}

// VolumeLabel returns the ASCII volume label recorded in device's mounted
// volume's home block (real VMS's own VOLNAM: whatever INITIALIZE/VOLUME
// SET wrote there when the container was first initialized — see the
// sibling ods2 module's ondisk.HomeBlock.VolumeName), and whether device
// has anything mounted at all.
//
// This exists purely so a caller displaying mount status (SHOW DEVICE/
// FULL, internal/dclcmd/device.go's ShowDevices) doesn't need to import
// the sibling ods2 module's own volume/ondisk types just to read one
// string field — keeping that dependency confined to this package, the
// one place govax code is allowed to reach into ods2 directly (see
// mount.go's own package-level design note in
// docs/planning/PHASE-22 - ODS2.md).
//
// A volume set's label lives on every member's home block identically (it
// describes the logical volume as a whole, not any one member disk), so
// reading it off the first member (Devices[0]) is always correct even for
// a multi-disk mount — not that this phase's MountTable.Mount ever passes
// more than one container in anyway (see its own doc comment).
func (t *MountTable) VolumeLabel(device string) (string, bool) {
	entry, ok := t.mounts[normalizeDeviceName(device)]
	if !ok {
		return "", false
	}

	return entry.Volume.Devices[0].Home.VolumeName, true
}

// VolumeHome is what a mounted volume's home block says of it that SHOW
// DEVICE/FULL shows: its owner, its protection (a VMS protection mask,
// set bits deny), and its default extend quantity.
type VolumeHome struct {
	Owner      security.UIC
	Protection uint16
	Extend     uint16

	// Characteristics is the home block's volume characteristics, the
	// ondisk.Vch* bits; RetainMin and RetainMax its retention periods,
	// VMS delta times (negative, in 100 ns units; 0 for none).
	Characteristics      uint16
	RetainMin, RetainMax int64
}

// Home returns device's mounted volume's VolumeHome, read off its first
// member's home block as VolumeLabel reads the label, and whether
// anything is mounted there.
func (t *MountTable) Home(device string) (VolumeHome, bool) {
	entry, ok := t.mounts[normalizeDeviceName(device)]
	if !ok {
		return VolumeHome{}, false
	}

	h := entry.Volume.Devices[0].Home

	return VolumeHome{
		Owner: uicOf(h.VolumeOwner), Protection: h.Protection, Extend: h.DefaultExtendSize,
		Characteristics: h.VolumeCharacteristics, RetainMin: int64(h.RetentionMin), RetainMax: int64(h.RetentionMax),
	}, true
}

// SetVolumeHome gives device's mounted volume, for this mount, the owner
// and protection a mount asked for ($MOUNT's MNT$_OWNER and MNT$_VPROT,
// MOUNT's /OWNER_UIC and /PROTECTION; docs/planning/PHASE-193 - mount
// services.md, Decision 4), each when its has is true. They replace what
// the volume's home block says in the copy read at the mount, which the
// access checks (headerProfile's VolumeOwner) and Home read; the home
// block on the volume is never written (ods2 writes one only when it
// initializes a volume), so the next mount reads the volume's own again.
// It reports whether anything is mounted there.
func (t *MountTable) SetVolumeHome(device string, owner security.UIC, hasOwner bool, protection uint16, hasProtection bool) bool {
	entry, ok := t.mounts[normalizeDeviceName(device)]
	if !ok {
		return false
	}

	for _, dev := range entry.Volume.Devices {
		if hasOwner {
			dev.Home.VolumeOwner = diskUIC(owner)
		}

		if hasProtection {
			dev.Home.Protection = protection
		}
	}

	return true
}

// VolumeStats returns device's mounted volume's live space/file-count
// statistics (github.com/tucats/ods2/volume's own Stats, read straight
// off the on-disk bitmaps -- see that function's doc comment for why it
// works whether device was mounted /WRITE or /NOWRITE), and whether
// device currently has anything mounted at all.
//
// Like VolumeLabel, this reads Devices[0] on the assumption that Mount
// (this package's own, and console's Console.Mount above it) never
// passes more than one container -- see VolumeLabel's own doc comment.
//
// A false mounted return means "nothing mounted here" (the zero
// VolumeStats, nil error). A true mounted with a non-nil error means
// something is mounted but the on-disk scan itself failed (a corrupt or
// unreadable volume) -- distinct from "not mounted" so a caller like
// SHOW DEVICE/FULL can tell the two apart if it ever needs to.
func (t *MountTable) VolumeStats(device string) (volume.VolumeStats, bool, error) {
	entry, ok := t.mounts[normalizeDeviceName(device)]
	if !ok {
		return volume.VolumeStats{}, false, nil
	}

	stats, err := volume.Stats(entry.Volume.Devices[0])

	return stats, true, err
}

// VolumeSpace is VolumeStats without the file count (FileCount is
// always 0): the cluster size, maximum files, total blocks, and free
// blocks, for every caller that doesn't show how many files the volume
// holds. Counting files reads every file header slot up to the volume's
// maximum, 38,900 on an RD54, a few milliseconds each time; this reads
// the storage control block and the storage bitmap only. A drive asks
// for its size at every mount, and $GETDVI and SHOW DEVICE at every
// call (docs/PERFORMANCE.md, "Check: the system volume's refresh at
// every start", R4).
//
// The total is the storage control block's (VBN 1 of BITMAP.SYS), as
// VolumeStats has it. The free blocks are counted from the volume's
// in-memory bitmap when it is mounted for writing, which has what this
// session allocated and freed, whether flushed or not; on a read-only
// volume, which nothing changes, the bitmap is read from the volume.
func (t *MountTable) VolumeSpace(device string) (volume.VolumeStats, bool, error) {
	entry, ok := t.mounts[normalizeDeviceName(device)]
	if !ok {
		return volume.VolumeStats{}, false, nil
	}

	dev := entry.Volume.Devices[0]

	// BITMAP.SYS, by its fixed file ID: VBN 1 is the storage control
	// block, the bitmap's bits start at VBN 2.
	bitmap, err := entry.Volume.OpenFID(ondisk.BitmapFileFid)
	if err != nil {
		return volume.VolumeStats{}, true, err
	}

	block := make([]byte, ondisk.BlockSize)
	if err := bitmap.ReadBlock(1, block); err != nil {
		return volume.VolumeStats{}, true, fmt.Errorf("reading the storage control block: %w", err)
	}

	scb, err := ondisk.DecodeStorageControlBlock(block)
	if err != nil {
		return volume.VolumeStats{}, true, err
	}

	stats := volume.VolumeStats{
		ClusterSize: dev.Home.ClusterSize,
		MaxFiles:    dev.Home.MaxFiles,
		TotalBlocks: scb.VolumeSize,
	}

	clusterSize := uint32(dev.Home.ClusterSize)
	if clusterSize == 0 {
		return volume.VolumeStats{}, true, errors.New("the home block's cluster size is zero")
	}

	// A writable volume's bitmap is the one its allocations use, kept in
	// memory (ods2's Device.Bitmap loads it once per mount).
	if entry.Writable {
		bm, err := dev.Bitmap()
		if err != nil {
			return volume.VolumeStats{}, true, err
		}

		stats.FreeBlocks = bm.FreeClusters() * clusterSize

		return stats, true, nil
	}

	free, err := freeClusters(bitmap, scb, clusterSize, dev.Container.Blocks())
	if err != nil {
		return volume.VolumeStats{}, true, err
	}

	stats.FreeBlocks = free * clusterSize

	return stats, true, nil
}

// freeClusters counts the clusters a read-only volume's storage bitmap,
// the file bitmap, shows free: a set bit is a free cluster. The bitmap
// covers the smaller of the volume's size and the container's blocks
// (containerBlocks), as ods2 reads it, so a damaged control block claiming
// more blocks than the container has can't make this read past it.
func freeClusters(bitmap *volume.File, scb ondisk.StorageControlBlock, clusterSize uint32, containerBlocks uint32) (uint32, error) {
	volumeSize := min(uint64(scb.VolumeSize), uint64(containerBlocks))
	total := uint32((volumeSize + uint64(clusterSize) - 1) / uint64(clusterSize))

	block := make([]byte, ondisk.BlockSize)

	var free uint32

	// Each bitmap block holds 4,096 clusters' bits, the last block's
	// trailing bits past the volume's end not counted.
	const bitsPerBlock = ondisk.BlockSize * 8

	for first := uint32(0); first < total; first += bitsPerBlock {
		if err := bitmap.ReadBlock(2+first/bitsPerBlock, block); err != nil {
			return 0, fmt.Errorf("reading the storage bitmap: %w", err)
		}

		for c := uint32(0); c < bitsPerBlock && first+c < total; c++ {
			if ondisk.BitmapTest(block, c) {
				free++
			}
		}
	}

	return free, nil
}

// Operations returns how many logical I/O operations (block reads and
// writes) ods2 has done on device's mounted volume since it was mounted,
// as a longword (VMS's UCB$L_OPCNT, which SHOW DEVICE/FULL calls
// "Operations completed" and $GETDVI's DVI$_OPCNT returns), and whether
// anything is mounted there. Like VolumeStats, it reads Devices[0].
func (t *MountTable) Operations(device string) (uint32, bool) {
	entry, ok := t.mounts[normalizeDeviceName(device)]
	if !ok {
		return 0, false
	}

	return uint32(entry.Volume.Devices[0].Operations()), true
}

// FilesOpen is what is open on device's mounted volume that refuses a
// dismount ending it, as a dismount would refuse it, or nil when nothing
// is (or nothing is mounted there): for DISMOUNT's checks before it asks
// for the dismount (docs/planning/PHASE-193 - mount services.md,
// Decision 8).
func (t *MountTable) FilesOpen(device string) *FilesOpenError {
	key := normalizeDeviceName(device)

	entry, ok := t.mounts[key]
	if !ok {
		return nil
	}

	return t.filesOpen(key, entry)
}

// filesOpen is FilesOpen of entry, mounted on key. The quota file the
// mount holds open isn't a user's, and closes with the mount.
func (t *MountTable) filesOpen(key string, entry *mountedVolume) *FilesOpenError {
	n := t.userFilesOpen(entry)
	if n <= 0 {
		return nil
	}

	return &FilesOpenError{Device: key, PageFiles: entry.pageFiles, UserFiles: max(n-entry.pageFiles, 0)}
}

// OpenFiles returns how many files are open on device's mounted volume
// (SHOW DEVICE's transaction count), or 0 with nothing mounted there.
func (t *MountTable) OpenFiles(device string) int {
	entry, ok := t.mounts[normalizeDeviceName(device)]
	if !ok {
		return 0
	}

	return entry.Volume.OpenFiles()
}

// DirectoryExists reports whether dir, a directory specification such as
// "[WORK]" or "[WORK.SUB]", names an existing directory on the volume
// mounted on device. A device with nothing mounted, or a dir that isn't a
// directory specification, is an error.
func (t *MountTable) DirectoryExists(device, dir string) (bool, error) {
	entry, ok := t.mounts[normalizeDeviceName(device)]
	if !ok {
		return false, fmt.Errorf("rms: %s: not mounted", normalizeDeviceName(device))
	}

	spec, sts := scanSpec(dir)
	if sts != 0 {
		return false, &NameError{Spec: dir, Status: sts}
	}

	if spec.Name != "" || spec.Type != "" || spec.Version != "" || spec.Recursive {
		return false, fmt.Errorf("rms: directory %q: %w", dir, ErrNotDirectorySpec)
	}

	_, err := filespec.ResolveDirectory(entry.Volume, spec.Dirs)

	return err == nil, nil
}

// Writable reports whether device's mounted volume was mounted with write
// access (Mount's own writable argument) — what a later SYS$CREATE/
// SYS$PUT handler is expected to check before attempting to write, so
// that writing to a read-only-mounted volume fails with a clear,
// RMS-level rmsPrivilegeViolation status (status.go) instead of an
// obscure ods2-level error partway through the attempt.
//
// Writable reports false for a device with nothing mounted at all — the
// same "no, you can't write here" answer a genuinely read-only mount
// would give — on the assumption that a caller who needs to tell those
// two cases apart (no mount at all, versus a read-only mount) has already
// called Lookup first to check.
func (t *MountTable) Writable(device string) bool {
	entry, ok := t.mounts[normalizeDeviceName(device)]

	return ok && entry.Writable
}
