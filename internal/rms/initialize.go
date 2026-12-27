package rms

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/tucats/govax/internal/hostlock"
	"github.com/tucats/govax/internal/hostpath"
	"github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/vmserrors"
	"github.com/tucats/ods2/diskimage"
	"github.com/tucats/ods2/volume"
)

// This file implements docs/planning/PHASE-23 - Files-11 console cmds.md subtask 4:
// the internal/rms half of the console INITIALIZE/CONTAINER command --
// formatting a brand-new, empty ODS-2 volume from nothing, as opposed to every
// other command in this package (Mount, resolveVolume, ...), which all operate
// on a volume that already exists.
//
// # Why this matters, for a reader new to VMS
//
// Before a device can be MOUNTed and used, *something* has to build the
// on-disk data structures a mounted ODS-2 volume expects to find -- an
// index file listing every other file, a master file directory, a bitmap
// tracking free space, and so on. INITIALIZE is that "something": it
// starts from a blank, unformatted container and writes just enough
// structure to make it a valid, empty volume. Real VMS's own INITIALIZE
// command does exactly this to a physical disk; here it does the same
// thing to a container file standing in for one (see
// docs/planning/PHASE-22 - ODS2.md for how containers already stand in for
// physical disks elsewhere in this project).
//
// This is also why INITIALIZE doesn't take a device name the way MOUNT
// does: a freshly initialized volume isn't attached to anything yet. An
// operator runs MOUNT separately afterward to attach it to whichever
// device name they choose -- matching real VMS, where INITIALIZE formats
// a volume without mounting it.

// InitializeContainer creates a new, zero-filled host file at path sized to
// hold blocks 512-byte blocks, and formats it as a fresh, empty ODS-2
// volume -- the Go equivalent of real VMS's own INITIALIZE command, and
// this project's direct behavioral match for the sibling ods2 module's own
// cmdInitialize (github.com/tucats/ods2/cmd/ods2/internal/session/
// initialize.go), read here purely as a *behavioral* spec (see
// docs/planning/PHASE-23 - Files-11 console cmds.md's "Why this phase looks
// different from most others").
//
// Matching real VMS's own INITIALIZE (and ods2's own cmdInitialize), the
// freshly built volume is *not* mounted -- a caller runs MountTable.Mount
// separately afterward, on whatever device name they choose, exactly the
// way an operator's own MOUNT command follows a real INITIALIZE.
//
// label becomes the new volume's on-disk label (its VOLNAM, what SHOW
// DEVICE/FULL and this package's own VolumeLabel display later); an empty
// label defaults to "NONAME", matching ods2's own cmdInitialize and, one
// level further down, volume.InitializeOptions.Label's own documented
// default. clusterSize selects the volume's allocation unit in blocks
// (how many blocks are handed out together every time a file grows); 0
// selects volume.Initialize's own default of 1 block per cluster -- a fine
// choice for the small, synthetic containers this project's own
// INITIALIZE mostly builds.
//
// Any failure -- blocks is 0, path can't be created (a missing parent
// directory, a permissions problem, ...), or the container is too small
// for even the minimal reserved-file layout every ODS-2 volume needs --
// is returned as a plain Go error; internal/console's own thin wrapper
// (initialize.go) is what translates that into a real, numbered VMS
// status for the operator to see (docs/planning/PHASE-23 - Files-11 console
// cmds.md's "Status-code / error translation" design section).
func InitializeContainer(path string, blocks uint32, label string, clusterSize uint16, devType string) error {
	return InitializeContainerWith(path, blocks, label, clusterSize, devType, ContainerSpace{})
}

// ContainerSpace is what a new volume's index file and MFD are made with,
// VMS INITIALIZE's /HEADERS and /DIRECTORIES; zero is the default for each.
//
// Headers made up front keep the index file in one extent, as VMS's
// INITIALIZE makes it, however many files the volume will hold: grown a
// piece at a time, it ends up needing an extension header, which VMS 7.1's
// file system couldn't read on a volume govax made (docs/planning/PHASE-111
// - Fortran 90 milestone.md, subtask 11). Directories give the MFD room for
// that many entries, so VMS can insert a name without extending it.
type ContainerSpace struct {
	Headers     uint32
	Directories uint32

	// MaxFiles is /MAXIMUM_FILES, and Extension /EXTENSION, the volume's
	// default extension quantity; zero is the default for each.
	MaxFiles  uint32
	Extension uint16

	// Clock is the system's time in VMS's format, which the volume's
	// dates are taken from; nil is the host's (volclock.go).
	Clock func() uint64
}

// InitializeContainerWith is InitializeContainer with the index file's and
// the MFD's space given.
func InitializeContainerWith(path string, blocks uint32, label string, clusterSize uint16, devType string,
	space ContainerSpace,
) error {
	// "~/work.dsk" is in the home directory (internal/hostpath).
	expanded, err := hostpath.Expand(path)
	if err != nil {
		return &ContainerCreateError{Path: path, Err: err}
	}

	path = expanded

	// If blocks were not specified, but a known device type was given, use it's max block
	// size as the container size. If the device was specified but is invalid, complain that
	// it's a bad device name. Otherwise, complain that SIZE was invalid/missing.
	if blocks == 0 {
		if devType != "" {
			devType = strings.ToUpper(devType)
			if devOptions, ok := io.KnownDeviceOptions[devType]; ok {
				blocks = devOptions.MaxBlock
			} else {
				return vmserrors.New(vmserrors.CLI_BADQUALIFIER, "DEVICE")
			}
		} else {
			return vmserrors.New(vmserrors.CLI_BADQUALIFIER, "SIZE")
		}
	}

	// A new container is the owner's alone, as govax's other host files
	// are: it holds every file on the volume (docs/SECURITY.md, finding
	// S1-11). diskimage.Create would make it with the umask's mode, so it
	// is made first, empty, with 0600, which Create's truncation keeps;
	// one that exists keeps the mode it has.
	if err := createOwnerOnly(path); err != nil {
		return &ContainerCreateError{Path: path, Err: err}
	}

	// A container in use, in this session or another, is left alone.
	err = hostlock.Guard(path, func() error { return formatContainer(path, blocks, label, clusterSize, space) })
	if errors.Is(err, hostlock.ErrLocked) {
		return &ContainerBusyError{Path: path}
	}

	return err
}

// formatContainer makes the container at path, its lock held, and the
// volume in it.
func formatContainer(path string, blocks uint32, label string, clusterSize uint16, space ContainerSpace) error {
	c, err := diskimage.Create(path, blocks)
	if err != nil {
		return &ContainerCreateError{Path: path, Err: err}
	}

	// diskimage.Create always succeeds in creating the host file before
	// volume.Initialize ever runs, so this container must be closed on
	// every return path from here on -- including a failing
	// volume.Initialize, which otherwise would leak the open file handle
	// even though the (now half-formatted) file itself is left behind for
	// the operator to clean up or retry over, matching real INITIALIZE's
	// own "a failed format doesn't try to guess whether to delete what it
	// was writing" behavior.
	defer func() { _ = c.Close() }()

	opts := initializeOptions(label, clusterSize)
	opts.Headers, opts.Directories = space.Headers, space.Directories
	opts.MaxFiles, opts.Extension = space.MaxFiles, space.Extension
	opts.Clock = clockFrom(space.Clock)

	if err := volume.Initialize(c, opts); err != nil {
		return fmt.Errorf("rms: initializing %s: %w", path, err)
	}

	return nil
}

// ContainerCreateError is a container file InitializeContainerWith
// couldn't make: the host's error creating or sizing it, Err, which the
// caller turns into RMS's condition for the file (a directory that isn't
// there, a protection the host refuses).
type ContainerCreateError struct {
	Path string
	Err  error
}

func (e *ContainerCreateError) Error() string {
	return fmt.Sprintf("rms: initializing %s: %v", e.Path, e.Err)
}

func (e *ContainerCreateError) Unwrap() error { return e.Err }

// containerMode is a new container's mode: its owner's alone.
const containerMode = 0o600

// createOwnerOnly makes path, an empty file with containerMode, if it
// doesn't exist; an existing one is left as it is.
func createOwnerOnly(path string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, containerMode)

	switch {
	case errors.Is(err, fs.ErrExist):
		return nil
	case err != nil:
		return err
	}

	return f.Close()
}
