package dclcmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/tucats/govax/internal/hostlock"
	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/sysvol"
	"github.com/tucats/govax/internal/vmserrors"
)

// This file mounts the system volume (docs/planning/PHASE-87 - system volume.md):
// the container govax mounts every time it starts, before its startup
// procedure runs, holding the files internal/sysvol lists. It is made the
// first time, from govax's built-in files; a second session finds it in
// use and mounts it read-only; and a volume that can't be used is a
// warning, after which govax starts from its built-in files as it did
// before there was a system volume.

// SystemFileName is the system volume's container's name when the
// configuration and the command line name none: cmd/govax keeps it in
// the profile's root, beside govax's other files (Decision 0;
// docs/planning/PHASE-173 - profile roots.md).
const SystemFileName = "govax-system.dsk"

// NoSystemVolume, as the container's name, starts govax with no system
// volume at all (--system-file none).
const NoSystemVolume = "none"

// SystemVolume describes the system volume MountSystemVolume mounts. Each
// field may be empty, taking its default.
type SystemVolume struct {
	// File is the container's host path, or NoSystemVolume for no
	// volume. A leading "~/" is the user's home directory. It must be
	// given: cmd/govax gives SystemFileName in the profile's root when
	// nothing else names one.
	File string

	// Device is the device it is mounted on, sysvol.DefaultDevice (DUA0)
	// if empty; a controller with no unit (DUA) is its next free unit
	// (ResolveUnit).
	Device string

	// Type is the disk type a new container is made as, and the device is
	// defined as: sysvol.DefaultType (RD54) if empty.
	Type string

	// Initialize is --system-initialize: the volume is made again even if
	// it exists, the old container kept beside it as FILE.old.
	Initialize bool

	// Refresh is --system-refresh: the volume, mounted for writing, is
	// brought up to date in full even when its refresh stamp says it is
	// current (sysstamp.go).
	Refresh bool

	// Identity names the running govax for the refresh stamp: a start
	// whose identity is the stamp's, and whose container is as the stamp
	// describes it, skips the refresh (sysstamp.go). cmd/govax gives the
	// executable's version, path, size, and modification time. Empty, no
	// stamp is read or made, and every writable mount refreshes in full.
	Identity string
}

// SystemVolumeResult says what MountSystemVolume did.
type SystemVolumeResult struct {
	// Mounted is whether a system volume is mounted; the rest are
	// meaningful only if it is.
	Mounted bool

	// Device is the device it is mounted on ("DUA0").
	Device string

	// Path is its container's host path.
	Path string

	// Writable is whether it is mounted for writing; it isn't when
	// another session holds it (Shared) or its file can only be read.
	Writable bool

	// Shared is whether another govax session holds it (Decision 7).
	Shared bool

	// Created is whether it was made by this call (for the first time,
	// or again by Initialize).
	Created bool

	// Refreshed is whether its files were brought up to date in full
	// (sysvol.Refresh); a writable volume whose refresh stamp said it
	// was current wasn't.
	Refreshed bool

	// Stamp makes the volume's refresh stamp as the session ends
	// (SystemStamp.Finish, after the volumes are dismounted); nil when
	// none is to be made.
	Stamp *SystemStamp
}

// MountSystemVolume mounts the system volume v describes, making it
// first if it doesn't exist or v.Initialize asks, and records it as the
// system volume (rms.MountTable.SetSystem). Mounted for writing, the
// volume is filled or refreshed with this govax's files
// (refreshSystemVolume). Nothing it finds stops
// govax's startup: a volume that can't be used is MOUNT_NOSYSVOL's
// warning, and the result says no volume is mounted. Informational
// messages are shown only when the console is verbose.
func (c *Context) MountSystemVolume(v SystemVolume) SystemVolumeResult {
	file := strings.TrimSpace(v.File)
	if file == "" {
		return c.noSystemVolume(file, vmserrors.Reason("no container is named"))
	}

	if strings.EqualFold(file, NoSystemVolume) {
		return SystemVolumeResult{}
	}

	path, err := expandHome(file)
	if err != nil {
		return c.noSystemVolume(file, err)
	}

	devType := strings.ToUpper(strings.TrimSpace(v.Type))
	if devType == "" {
		devType = sysvol.DefaultType
	}

	typeOptions, knownType := iodev.DiskTypeOptions(devType)
	if !knownType {
		return c.noSystemVolume(path, unknownDiskType(devType))
	}

	deviceText := strings.TrimSpace(v.Device)
	if deviceText == "" {
		deviceText = sysvol.DefaultDevice
	}

	device := c.ResolveUnit(deviceText)

	if _, mounted := c.Mounts.Lookup(device); mounted {
		return c.noSystemVolume(path, mountFailure(vmserrors.MOUNT_DEVMOUNT))
	}

	open, err := c.openSystemContainer(path, devType, v.Initialize)
	if err != nil {
		return c.noSystemVolume(path, err)
	}

	result := SystemVolumeResult{Device: device, Path: path, Shared: open.shared, Created: open.created}

	// The device takes the type unless something already defined it, as
	// the default volume's does (defvolume.go).
	_, predefined := c.Devices.Find(device)

	// Mounted for writing unless another session holds it; a container
	// that can only be read is mounted read-only.
	writeLocked := false
	result.Writable = !open.shared

	// The container is a standing attachment (MountStanding), which
	// DISMOUNT leaves in its drive.
	//
	// The attachment takes the lock from here on, on its own open file,
	// which would find open.lock held. A session that gets in between is
	// the first one, and this one the second.
	_ = open.lock.Close()

	writable, err := c.mountStanding(device, path, result.Writable, open.shared)
	if containerBusy(err) {
		open.shared, open.created, open.oldPath = true, false, ""
		result.Shared, result.Created, result.Writable = true, false, false

		writable, err = c.mountStanding(device, path, false, true)
	}

	if err != nil {
		return c.noSystemVolume(path, err)
	}

	if result.Writable && !writable {
		result.Writable, writeLocked = false, true
	}

	if label, _ := c.Mounts.VolumeLabel(device); !strings.EqualFold(strings.TrimSpace(label), sysvol.Label) {
		_ = c.Dismount(device)
		_ = c.Mounts.Detach(device)

		return c.noSystemVolume(path, wrongVolumeLabel(strings.ToUpper(strings.TrimSpace(label)), sysvol.Label))
	}

	if d, found := c.Devices.Find(device); found && !predefined {
		d.DevType = typeOptions.DevType
		d.Cylinders = typeOptions.Cylinders
		d.Sectors = typeOptions.Sectors
		d.MaxBlock = typeOptions.MaxBlock
	}

	c.Mounts.SetSystem(device)
	c.defineSystemNames(device)

	result.Mounted = true

	if open.oldPath != "" {
		c.info(vmserrors.New(vmserrors.MOUNT_SYSINIT, path, open.oldPath))
	} else if open.created {
		c.info(vmserrors.New(vmserrors.MOUNT_CREATED, path, devType, sysvol.Label))
	}

	if open.shared {
		if c.RTL != nil {
			c.RTL.System.ReportHostLock(path, "the system volume is read-only in this session")
		}

		c.info(vmserrors.New(vmserrors.MOUNT_SYSREADONLY, path))
	}

	c.reportMounted(device, writeLocked)

	// A volume mounted for writing is filled, if it's new, or brought up
	// to date with this govax's files (Decision 3), unless its refresh
	// stamp says nothing has changed since its last refresh (sysstamp.go);
	// a read-only one is used as it is.
	if result.Writable {
		current := beginStamp(path, v.Identity, open.created, v.Refresh)

		ok := true
		if !current {
			ok = c.refreshSystemVolume(device, open.created)
			result.Refreshed = ok
		}

		if ok {
			result.Stamp = c.armStamp(device, path, v.Identity)
		}
	}

	return result
}

// containerBusy reports whether err is mountStanding's refusal of a
// container another govax process has.
func containerBusy(err error) bool {
	var refused vmserrors.ConditionError

	return errors.As(err, &refused) && refused.Status == vmserrors.MountContainerCodes["BUSY"]|stsInhibitMsg
}

// refreshSystemVolume fills or refreshes the system volume on device
// (sysvol.Refresh) and reports what it did: each file the user changed
// that a newer govax copy didn't replace, always, since each is said only
// once; and, when the console is verbose, how many files were written on
// a volume that was there already (a new one's CREATED says enough). A
// failure is SYSFILES's warning, and the volume stays mounted as it is.
// It reports whether the refresh was done (an update log it couldn't
// write doesn't count against it).
func (c *Context) refreshSystemVolume(device string, created bool) bool {
	report, err := sysvol.Refresh(c.systemFiles(device))
	if err != nil {
		c.Printf("%%%s\n", vmserrors.Wrap(vmserrors.MOUNT_SYSFILES, systemFilesCause(err), device+":"))

		return false
	}

	for _, change := range report.Changes {
		if change.Notify {
			c.Printf("%%%s\n", vmserrors.New(vmserrors.MOUNT_SYSKEPT, device+":"+change.File.Spec()))
		}

		// A help library's modules the user changed, each by name
		// (docs/planning/PHASE-90 - VMS help.md, Decision 7).
		for _, module := range change.KeptModules {
			c.Printf("%%%s\n", vmserrors.New(vmserrors.MOUNT_SYSKEPT, device+":"+change.File.Spec()+"("+module+")"))
		}
	}

	// What the refresh wrote on a volume that was there already goes in
	// the update log; a new volume's files are all govax's first copies.
	if !created {
		if err := c.logSystemUpdates(device, report.Updates(), time.Now()); err != nil {
			c.Printf("%%%s\n", vmserrors.Wrap(vmserrors.MOUNT_SYSFILES, rms.Explain(err, true), device+":"+sysvol.UpdateLogSpec))
		}
	}

	if written := report.Count(sysvol.Written) + report.Count(sysvol.Updated); written > 0 && !created {
		files := "1 file"
		if written > 1 {
			files = fmt.Sprintf("%d files", written)
		}

		c.info(vmserrors.New(vmserrors.MOUNT_SYSUPDATED, files, device+":"))
	}

	return true
}

// logSystemUpdates adds a line for each of updates to the update log on
// the system volume on device (sysvol.UpdateLogSpec), each with the time
// now, the action, and the file or LIBNAME(MODULE): the log is made, a
// text file of variable-length records, if it isn't there, and otherwise
// added to at its end, as DCL's OPEN/APPEND adds to a file. A new log
// gets the system volume's file profile (sysvol.FileProfile). With nothing
// to log, the log isn't touched.
func (c *Context) logSystemUpdates(device string, updates []sysvol.Update, now time.Time) error {
	if len(updates) == 0 {
		return nil
	}

	_, exists, err := c.systemFiles(device).ReadFile(sysvol.UpdateLogSpec)
	if err != nil {
		return err
	}

	access := rms.DCLAccess{Append: true}
	if !exists {
		access = rms.DCLAccess{Write: true, Variable: true}
	}

	f, err := c.ContainerSession.OpenDCLFile(rms.FileLocation{Name: device + ":" + sysvol.UpdateLogSpec}, access)
	if err != nil {
		return err
	}

	// VMS's way of writing a time: " 8-NOV-2026 14:03:22".
	stamp := strings.ToUpper(now.Format("_2-Jan-2006 15:04:05"))

	for _, u := range updates {
		line := fmt.Sprintf("%s  %-8s  %s", stamp, strings.ToUpper(u.Action), u.Name)
		if sts := f.Put([]byte(line)); sts&1 == 0 {
			_ = f.Close()

			return fmt.Errorf("writing %s: status %%X%08X", f.Name, sts)
		}
	}

	if err := f.Close(); err != nil {
		return err
	}

	if !exists {
		return c.systemFiles(device).SetProfile(sysvol.UpdateLogSpec, sysvol.FileProfile)
	}

	return nil
}

// systemContainer is what openSystemContainer found or made.
type systemContainer struct {
	// lock is the host lock taken on the container, or nil when another
	// session holds it (shared).
	lock *hostlock.Lock

	// shared is whether another govax session holds it.
	shared bool

	// created is whether the container is new.
	created bool

	// oldPath is where --system-initialize put the old container, or "".
	oldPath string
}

// openSystemContainer finds the system volume's container at path, or
// makes it (of type devType, labeled sysvol.Label), and takes the host
// lock on it. With initialize, an existing container no other session
// holds is renamed FILE.old (replacing an older one) and a new one made;
// one another session holds is left alone, shared, as a second session
// can't make the volume again under the first.
//
// A new container is locked while it's made, and as soon as it is. Two
// sessions starting at the same moment could both find no container; the
// lock makes one of them the second session, so neither writes the
// other's.
func (c *Context) openSystemContainer(path, devType string, initialize bool) (systemContainer, error) {
	var found systemContainer

	_, err := os.Stat(path)

	switch {
	case err == nil:
		lock, err := hostlock.TryLock(path)

		switch {
		case errors.Is(err, hostlock.ErrLocked):
			found.shared = true

			return found, nil
		case err != nil && !hostlock.Unsupported(err):
			return found, err
		}

		if !initialize {
			found.lock = lock

			return found, nil
		}

		// Locked until it has its new name, so that no session starting
		// now takes it for the system volume.
		found.oldPath = path + ".old"
		err = os.Rename(path, found.oldPath)
		_ = lock.Close()

		if err != nil {
			return found, err
		}

	case !errors.Is(err, os.ErrNotExist):
		return found, err
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return found, err
	}

	if err := c.InitializeContainer(path, 0, sysvol.Label, 0, devType); containerBusy(err) {
		// Another session has made it since.
		return systemContainer{shared: true}, nil
	} else if err != nil {
		return found, err
	}

	found.created = true

	lock, err := hostlock.TryLock(path)

	switch {
	case errors.Is(err, hostlock.ErrLocked):
		found.shared = true
	case hostlock.Unsupported(err):
	case err != nil:
		return found, err
	default:
		found.lock = lock
	}

	return found, nil
}

// noSystemVolume reports a system volume that can't be used, and why,
// and returns the result of mounting none.
func (c *Context) noSystemVolume(path string, cause error) SystemVolumeResult {
	c.volumeNotMounted(vmserrors.MOUNT_NOSYSVOL, path, cause)

	return SystemVolumeResult{}
}

// systemFiles returns the system volume on device as internal/sysvol's
// Volume: its files through RMS, by their full specifications.
func (c *Context) systemFiles(device string) sysvol.Volume {
	return systemFiles{c: c, device: device + ":"}
}

// systemFiles is sysvol.Volume over RMS, for the volume on device.
type systemFiles struct {
	c      *Context
	device string // "DUA0:"
}

// CreateDirectory makes dir on the volume, unless it is there already.
func (v systemFiles) CreateDirectory(dir string) error {
	if exists, err := v.c.Mounts.DirectoryExists(strings.TrimSuffix(v.device, ":"), dir); err == nil && exists {
		return nil
	}

	_, err := v.c.ContainerSession.CreateDirectory(v.device+dir, rms.CreateDirectoryOptions{})

	return err
}

// WriteFile writes a new version of spec: a text file as CREATE makes
// one, a binary one as LINK writes an image.
func (v systemFiles) WriteFile(spec string, records [][]byte, f sysvol.Format) error {
	kind := rms.TextRecords
	if f == sysvol.Binary {
		kind = rms.ImageBlocks
	}

	_, err := v.c.ContainerSession.CreateRecordFile(rms.FileLocation{Name: v.device + spec}, kind, records)

	return err
}

// SetProfile gives every version of spec its owner and protection, by SET
// SECURITY's own code (rms.Session.SecurityObjects): a directory's spec is
// its directory file's ("[SYSTEM]SYSLIB.DIR"). The volume is set up before
// any account logs in, as SYSTEM, which may change any file's profile.
func (v systemFiles) SetProfile(spec string, p sysvol.Profile) error {
	objects, err := v.c.ContainerSession.SecurityObjects(v.device + spec + ";*")
	if err != nil {
		return err
	}

	for _, o := range objects {
		if err := o.SetOwnerProtection(p.Owner, p.Protection); err != nil {
			return fmt.Errorf("%s: %w", o.Name, err)
		}
	}

	return nil
}

// ReadFile reads the highest version of spec, if there is one.
func (v systemFiles) ReadFile(spec string) ([][]byte, bool, error) {
	records, _, err := v.c.ContainerSession.ReadRecordFile(rms.FileLocation{Name: v.device + spec}, rms.TextRecords)

	var notFound *rms.NotFoundError

	switch {
	case errors.As(err, &notFound):
		return nil, false, nil
	case err != nil:
		return nil, false, err
	}

	return records, true, nil
}

// systemFilesCause is err, the failure to bring the system volume's files
// up to date, as SYSFILES's cause: a damaged manifest's own words, which
// name the record (sysvol.ManifestError), as a Reason; any other failure
// as RMS's condition.
func systemFilesCause(err error) error {
	var damaged *sysvol.ManifestError
	if errors.As(err, &damaged) {
		return vmserrors.Reason(damaged.Error())
	}

	return rms.Explain(err, true)
}
