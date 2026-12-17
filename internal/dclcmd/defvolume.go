package dclcmd

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmserrors"
)

// This file mounts the default volume: an ODS-2 container govax mounts
// (creating it first if need be) when it starts, and makes the default
// device and directory, so file commands work on the volume rather than
// the host's file system. cmd/govax fills a DefaultVolume in from the
// vax.default.volume.* configuration settings; with no container file
// configured, nothing happens and names go to the host as before.

// Defaults for the DefaultVolume fields a configuration leaves empty.
const (
	DefaultVolumeLabel     = "WORK"
	DefaultVolumeDevice    = "DUA" // the next free unit: DUA1 beside the system volume (units.go)
	DefaultVolumeType      = "RD54"
	DefaultVolumeDirectory = "[WORK]"
)

// DefaultVolume describes the volume MountDefaultVolume mounts. Every
// field but File may be empty, taking the default above.
type DefaultVolume struct {
	// File is the container's host path. A leading "~/" is the user's
	// home directory.
	File string

	// Label is the volume label: a new container's label, and the label
	// an existing container's volume must have. An empty Label means
	// "WORK" for a new container and no check on an existing one.
	Label string

	// Device is the device the volume is mounted on, such as "DUA1:", or
	// a controller alone, such as "DUA", for its next free unit.
	Device string

	// Type is the disk type (RD54, RA81, ...) that sizes a new container
	// and that a device not yet defined is defined as.
	Type string

	// Directory is the default directory, such as "[WORK]", which a new
	// container is given. One that isn't on the volume falls back to
	// the master file directory, [000000].
	Directory string
}

// MountDefaultVolume mounts v's container, creating and initializing it
// if it doesn't exist, and does a SET DEFAULT to its device and
// directory. A volume that can't be used is a warning, not a failure:
// startup goes on without it. Informational messages (created, mounted)
// are shown only when the console is verbose, so a one-shot command's
// output isn't cluttered with them.
func (c *Context) MountDefaultVolume(v DefaultVolume) {
	if strings.TrimSpace(v.File) == "" {
		return
	}

	path, err := expandHome(strings.TrimSpace(v.File))
	if err != nil {
		c.warnDefaultVolume(v.File, err)

		return
	}

	labelRequired := strings.TrimSpace(v.Label) != ""
	label := strings.ToUpper(strings.TrimSpace(v.Label))

	if label == "" {
		label = DefaultVolumeLabel
	}

	deviceText := strings.TrimSpace(v.Device)
	if deviceText == "" {
		deviceText = DefaultVolumeDevice
	}

	// A controller alone (DUA) is its next free unit (units.go).
	device := c.ResolveUnit(deviceText)

	if c.Mounts.IsSystem(device) {
		c.warnDefaultVolume(path, mountFailure(vmserrors.MOUNT_DEVMOUNT))

		return
	}

	devType := strings.ToUpper(strings.TrimSpace(v.Type))
	if devType == "" {
		devType = DefaultVolumeType
	}

	typeOptions, knownType := iodev.DiskTypeOptions(devType)
	if !knownType {
		c.warnDefaultVolume(path, unknownDiskType(devType))

		return
	}

	dir := strings.TrimSpace(v.Directory)
	if dir == "" {
		dir = DefaultVolumeDirectory
	} else if !strings.HasPrefix(dir, "[") && !strings.HasPrefix(dir, "<") {
		dir = "[" + strings.ToUpper(dir) + "]"
	}

	if _, mounted := c.Mounts.Lookup(device); mounted {
		c.warnDefaultVolume(path, mountFailure(vmserrors.MOUNT_DEVMOUNT))

		return
	}

	// A container that doesn't exist yet is created, with the configured
	// directory in it once it's mounted.
	created := false

	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		// Its directory is the owner's alone, as the container is
		// (docs/SECURITY.md, finding S1-11).
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			c.warnDefaultVolume(path, err)

			return
		}

		if err := c.InitializeContainer(path, 0, label, 0, devType); err != nil {
			c.warnDefaultVolume(path, err)

			return
		}

		created = true

		c.info(vmserrors.New(vmserrors.MOUNT_CREATED, path, devType, label))
	} else if err != nil {
		c.warnDefaultVolume(path, err)

		return
	}

	// The device takes the configured type unless something (an earlier
	// DEFINE/DEVICE) has already defined it. Mount defines it as a plain
	// disk, so the type is filled in once the mount has succeeded.
	_, predefined := c.Devices.Find(device)

	// Mount for writing if possible; a container that can only be read
	// (a read-only host file, say) is mounted read-only instead.
	// The container is a standing attachment (MountStanding), which
	// DISMOUNT leaves in its drive.
	writable, err := c.MountStanding(device, path, true)
	if err != nil {
		c.warnDefaultVolume(path, err)

		return
	}

	if d, found := c.Devices.Find(device); found && !predefined {
		d.DevType = typeOptions.DevType
		d.Cylinders = typeOptions.Cylinders
		d.Sectors = typeOptions.Sectors
		d.MaxBlock = typeOptions.MaxBlock
	}

	volLabel, _ := c.Mounts.VolumeLabel(device)
	volLabel = strings.ToUpper(strings.TrimSpace(volLabel))

	if labelRequired && volLabel != label {
		_ = c.Dismount(device)
		_ = c.Mounts.Detach(device)

		c.warnDefaultVolume(path, wrongVolumeLabel(volLabel, label))

		return
	}

	c.reportMounted(device, !writable)

	if created && writable {
		if _, err := c.ContainerSession.CreateDirectory(device+":"+dir, rms.CreateDirectoryOptions{}); err != nil {
			c.Printf("%%%s\n", vmserrors.Wrap(vmserrors.CREATE_DIRNOTCRE, rms.Explain(err, true), device+":"+dir))
		}
	}

	if exists, err := c.Mounts.DirectoryExists(device, dir); err != nil || !exists {
		c.Printf("%%%s\n", vmserrors.New(vmserrors.MOUNT_NODIR, dir, device+":"))

		dir = "[000000]"
	}

	if err := c.SetDefault(device + ":" + dir); err != nil {
		c.Printf("%%%s\n", err)
	}
}

// warnDefaultVolume reports a default volume that can't be used, and why.
func (c *Context) warnDefaultVolume(path string, cause error) {
	c.volumeNotMounted(vmserrors.MOUNT_NODEFAULT, path, cause)
}

// volumeNotMounted shows status's warning that the volume in the
// container file path wasn't mounted, the path in double quotes as it was
// configured, and under it the lines that say why (docs/planning/PHASE-157
// - normalized messages.md, D.3 and D.6), as VMS shows a second condition:
//
//	%MOUNT-W-NODEFAULT, default volume "/Users/me/work.dsk" not mounted
//	-MOUNT-F-OPENIN, error opening "/Users/me/work.dsk" as input
//	-RMS-E-PRV, insufficient privilege or file protection violation
//
// cause is one of:
//
//   - a message already (MOUNT's, INITIALIZE's): its lines;
//   - a Reason (vmserrors.Reason), a fact in words: -GOVAX-I-REASON;
//   - the host's error for the container file: RMS's condition for it.
func (c *Context) volumeNotMounted(status uint32, path string, cause error) {
	c.Printf("%%%s\n", vmserrors.New(status, rms.QuoteHost(path)))

	if cause != nil {
		c.Printf("%s\n", c.volumeCauseLines(cause, path))
	}
}

// volumeCauseLines is volumeNotMounted's lines for cause.
func (c *Context) volumeCauseLines(cause error, path string) string {
	var (
		reason    vmserrors.Reason
		condition vmserrors.ConditionError
		message   vmserrors.VMSError
		lines     []string
	)

	switch {
	case errors.As(cause, &condition), errors.As(cause, &message):
		// A message's own text is its first line; a wrapped Reason
		// follows it (wrongVolumeLabel).
		lines = append(lines, "-"+strings.TrimPrefix(firstMessage(cause), "%"))

		if errors.As(cause, &reason) {
			lines = append(lines, "-GOVAX-I-REASON, "+string(reason))
		}
	case errors.As(cause, &reason):
		lines = append(lines, "-GOVAX-I-REASON, "+string(reason))
	default:
		lines = append(lines, conditionLines(c.hostFileCondition(cause, path, false)))
	}

	return strings.Join(lines, "\n")
}

// firstMessage is err's message without the Reason a VMSError may wrap
// (wrongVolumeLabel's), which volumeCauseLines shows on its own line.
func firstMessage(err error) string {
	var message vmserrors.VMSError
	if errors.As(err, &message) {
		if _, isReason := message.Cause.(vmserrors.Reason); isReason {
			message.Cause = nil
		}

		return message.Error()
	}

	return err.Error()
}

// unknownDiskType is the reason a volume configured with a device type
// govax doesn't have isn't mounted: MOUNT's UNKDEV, and the type.
func unknownDiskType(devType string) error {
	return vmserrors.Wrap(vmserrors.MOUNT_UNKDEV, vmserrors.Reason(devType+" is not a disk type"))
}

// wrongVolumeLabel is the reason a volume whose label isn't the one
// configured isn't mounted: VMS's INCVOLLABEL, and the two labels.
func wrongVolumeLabel(found, want string) error {
	return vmserrors.Wrap(vmserrors.MOUNT_INCVOLLABEL,
		vmserrors.Reason("the volume is labeled "+found+", not "+want))
}

// info shows an informational message when the console is verbose.
func (c *Context) info(msg error) {
	if c.Verbose {
		c.Printf("%%%s\n", msg)
	}
}

// expandHome replaces a leading "~/" (or a path that is just "~") with
// the user's home directory, as a shell would.
func expandHome(path string) (string, error) {
	if path != "~" && !strings.HasPrefix(path, "~/") {
		return path, nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", vmserrors.Reason("the home directory isn't known")
	}

	return filepath.Join(home, strings.TrimPrefix(path, "~")), nil
}
