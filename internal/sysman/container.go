package sysman

import (
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/dcl"
	"github.com/tucats/govax/internal/rms"
)

// SYSMAN's CONTAINER commands (docs/planning/PHASE-191 - containers and
// devices.md, Decision 8): govax's own, for putting a container in a
// disk drive, taking it out, and showing the drives' containers, as an
// operator loads a pack on a VAX. VMS's SYSMAN has no such commands;
// SYSMAN's own ATTACH is DCL's process ATTACH, so these are a component
// with functions, as DISKQUOTA's are.
//
//	CONTAINER ATTACH device container [/NOWRITE]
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

// containerAttach is CONTAINER ATTACH.
func (u *Utility) containerAttach(r *dcl.Result) error {
	if u.ContainerAttach == nil {
		u.nodeError(ssAbort)

		return nil
	}

	device := strings.TrimSpace(r.String("DEVICE"))
	name := strings.TrimSpace(r.String("CONTAINER"))

	if _, err := u.ContainerAttach(device, name, r.Negated("WRITE")); err != nil {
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
	fmt.Fprintf(u.Out, "%-20s %-24s %-12s %s\n", "Device", "Container", "Volume", "Status")

	for _, a := range list {
		fmt.Fprintf(u.Out, "%-20s %-24s %-12s %s\n",
			"_"+u.Node+"$"+a.Device+":", u.containerName(a), u.containerLabel(a), u.containerStatus(a))
	}

	return nil
}

// containerName is how SHOW names a's container: its name in the list,
// or the host path to a process the host gate lets use the host, else
// "(host file)".
func (u *Utility) containerName(a rms.Attachment) string {
	if a.Name != a.Path {
		return a.Name
	}

	if u.ContainerName != nil {
		if name, ok := u.ContainerName(a.Path); ok {
			return name
		}
	}

	if u.HostAllowed != nil && u.HostAllowed() {
		return rms.QuoteHost(a.Path)
	}

	return "(host file)"
}

// containerLabel is the label of the volume in a's drive.
func (u *Utility) containerLabel(a rms.Attachment) string {
	if label, ok := u.Mounts.AttachedLabel(a.Device); ok {
		return label
	}

	return "(none)"
}

// containerStatus is a's state: mounted or not, write-locked, and
// whether it goes with its mount.
func (u *Utility) containerStatus(a rms.Attachment) string {
	var words []string

	if _, mounted := u.Mounts.Lookup(a.Device); mounted {
		words = append(words, "mounted")
	} else {
		words = append(words, "not mounted")
	}

	if a.WriteLocked {
		words = append(words, "write-locked")
	}

	if a.Kind == rms.AttachForMount {
		words = append(words, "for its mount")
	}

	return strings.Join(words, ", ")
}
