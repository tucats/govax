package sysman

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/tucats/govax/internal/dcl"
	"github.com/tucats/govax/internal/rms"
)

// SYSMAN's CONTAINER commands (docs/planning/PHASE-191 - containers and
// devices.md, Decision 8): govax's own, for putting a container in a
// disk drive, taking it out, and showing the drives' containers, as an
// operator loads a pack on a VAX; and for a reel in a tape drive the
// same way (docs/planning/PHASE-197 - tapes plan and containers.md,
// Decision 6), /CREATE making a reel that doesn't exist yet, blank. VMS's SYSMAN has no such commands;
// SYSMAN's own ATTACH is DCL's process ATTACH, so these are a component
// with functions, as DISKQUOTA's are.
//
//	CONTAINER ATTACH device container [/NOWRITE] [/CREATE] [/CAPACITY=m] [/STEP]
//	CONTAINER DETACH device
//	CONTAINER SHOW [device]
//
// Who may attach which container is DCL's decision (internal/dclcmd's
// containers.go), reached through the Utility's ContainerAttach and
// ContainerDetach; a refusal comes back as a ContainerFailure, shown as
// SYSMAN shows a failed command: NODERR, then the reason under it.

// ContainerFailure is a refused attach or detach as SYSMAN shows it:
// SYSMAN's message Ident with Args, or Status, a condition shown as
// itself; then Lines, each whole.
type ContainerFailure struct {
	Ident  string
	Args   []string
	Status uint32
	Lines  []string
}

func (f *ContainerFailure) Error() string {
	if f.Ident != "" {
		return "SYSMAN-" + f.Ident
	}

	return fmt.Sprintf("status %08X", f.Status)
}

// AttachRequest is a CONTAINER ATTACH: the drive and the container as
// typed, /NOWRITE (WriteLocked), /CREATE, and /CAPACITY=m, its text
// (Capacity, "" when not given), a reel's capacity in millions of bytes
// (docs/planning/PHASE-198 - magtape driver.md, Decision 6), which the
// ContainerAttach function reads.
type AttachRequest struct {
	Device, Name        string
	WriteLocked, Create bool
	Capacity            string

	// Step is /STEP: the reel the first of a series the drive's
	// stacker loads in turn (docs/planning/PHASE-203 - tapes
	// milestone.md, Decision 3).
	Step bool
}

// containerAttach is CONTAINER ATTACH.
func (u *Utility) containerAttach(r *dcl.Result) error {
	if u.ContainerAttach == nil {
		u.nodeError(ssAbort)

		return nil
	}

	req := AttachRequest{
		Device:      strings.TrimSpace(r.String("DEVICE")),
		Name:        strings.TrimSpace(r.String("CONTAINER")),
		WriteLocked: r.Negated("WRITE"),
		Create:      r.Present("CREATE") && !r.Negated("CREATE"),
		Step:        r.Present("STEP") && !r.Negated("STEP"),
	}

	if r.Present("CAPACITY") {
		req.Capacity = strings.TrimSpace(r.String("CAPACITY"))
	}

	if _, err := u.ContainerAttach(req); err != nil {
		u.containerFailure(err)
	}

	return nil
}

// containerDetach is CONTAINER DETACH.
func (u *Utility) containerDetach(r *dcl.Result) error {
	if u.ContainerDetach == nil {
		u.nodeError(ssAbort)

		return nil
	}

	if _, err := u.ContainerDetach(strings.TrimSpace(r.String("DEVICE"))); err != nil {
		u.containerFailure(err)
	}

	return nil
}

// containerFailure shows err, a refused attach or detach.
func (u *Utility) containerFailure(err error) {
	f, ok := err.(*ContainerFailure)
	if !ok {
		fmt.Fprintf(u.Out, "%%%s\n", err)

		return
	}

	u.message("SYSMAN", "NODERR", u.Node)

	if f.Ident != "" {
		fmt.Fprintln(u.Out, u.messageLine("-", "SYSMAN", f.Ident, f.Args...))
	} else {
		u.cause(f.Status, "-")
	}

	for _, line := range f.Lines {
		fmt.Fprintln(u.Out, line)
	}
}

// containerShow is CONTAINER SHOW [device]: a row for each drive with a
// container, its name the drive's or a prefix of it.
func (u *Utility) containerShow(r *dcl.Result) error {
	if u.Mounts == nil {
		u.nodeError(ssAbort)

		return nil
	}

	prefix := strings.TrimSpace(r.String("DEVICE"))
	if prefix != "" && u.Logicals != nil {
		if physical, err := rms.PhysicalDevice(u.Logicals, prefix); err == nil {
			prefix = physical
		}
	}

	list := u.Mounts.Attachments(prefix)
	if len(list) == 0 {
		u.message("SYSMAN", "NOCONTAINERS")

		return nil
	}

	fmt.Fprintf(u.Out, "Containers on node %s\n\n", u.Node)

	if r.Present("FULL") {
		u.containerShowFull(list)

		return nil
	}

	fmt.Fprintf(u.Out, "%-20s %-24s %-12s %s\n", "Device", "Container", "Volume", "Status")

	for _, a := range list {
		fmt.Fprintf(u.Out, "%-20s %-24s %-12s %s\n",
			"_"+u.Node+"$"+a.Device+":", u.containerName(a), u.containerLabel(a), u.containerStatus(a))
	}

	return nil
}

// containerShowFull is CONTAINER SHOW/FULL: each drive's line without
// the container, then on lines of their own, however long, the
// container's name in the list (for a listed one) and its host path
// ("Path:", to a process the host gate lets use the host), a blank line
// between drives.
func (u *Utility) containerShowFull(list []rms.Attachment) {
	fmt.Fprintf(u.Out, "%-20s %-12s %s\n", "Device", "Volume", "Status")

	for i, a := range list {
		if i > 0 {
			fmt.Fprintln(u.Out)
		}

		fmt.Fprintf(u.Out, "%-20s %-12s %s\n", "_"+u.Node+"$"+a.Device+":", u.containerLabel(a), u.containerStatus(a))

		if name, listed := u.listedName(a); listed {
			fmt.Fprintf(u.Out, "Container: %s\n", name)
		}

		switch {
		case u.HostAllowed != nil && u.HostAllowed():
			fmt.Fprintf(u.Out, "Path: %s\n", rms.QuoteHost(a.Path))
		case a.Name == a.Path:
			fmt.Fprintln(u.Out, "Path: (host file)")
		}
	}
}

// listedName is a's container's name in containers.json, and whether
// the list names it.
func (u *Utility) listedName(a rms.Attachment) (string, bool) {
	if a.Name != a.Path {
		return a.Name, true
	}

	if u.ContainerName != nil {
		if name, ok := u.ContainerName(a.Path); ok {
			return name, true
		}
	}

	return "", false
}

// containerName is how SHOW names a's container: its name in the list,
// or, to a process the host gate lets use the host, the host file's
// name and type alone (govax-system.dsk), the whole path being
// /FULL's; else "(host file)".
func (u *Utility) containerName(a rms.Attachment) string {
	if name, listed := u.listedName(a); listed {
		return name
	}

	if u.HostAllowed != nil && u.HostAllowed() {
		return filepath.Base(a.Path)
	}

	return "(host file)"
}

// containerLabel is the label of the volume in a's drive.
func (u *Utility) containerLabel(a rms.Attachment) string {
	// A mounted tape's is its mount's: a labeled volume's VOL1 label,
	// or the label a foreign mount was given. A reel not mounted isn't
	// read for one, which would move it.
	if m, mounted := u.Mounts.TapeMounted(a.Device); mounted && m.Label != "" {
		return m.Label
	}

	if label, ok := u.Mounts.AttachedLabel(a.Device); ok {
		return label
	}

	return "(none)"
}

// containerStatus is a's state: mounted or not, write-locked, and
// static, an attachment that outlives its volume's mounts (CONTAINER
// ATTACH's, the command line's), or dynamic, one that DISMOUNT ends
// (MOUNT/CONTAINER's); and stepping, a reel of a series that the
// drive's stacker follows with the next.
func (u *Utility) containerStatus(a rms.Attachment) string {
	var words []string

	_, tapeMounted := u.Mounts.TapeMounted(a.Device)
	if _, mounted := u.Mounts.Lookup(a.Device); mounted || tapeMounted {
		words = append(words, "mounted")
	} else {
		words = append(words, "not mounted")
	}

	if a.WriteLocked {
		words = append(words, "write-locked")
	}

	if a.Kind == rms.AttachForMount {
		words = append(words, "dynamic")
	} else {
		words = append(words, "static")
	}

	if a.Stepping {
		words = append(words, "stepping")
	}

	return strings.Join(words, ", ")
}
