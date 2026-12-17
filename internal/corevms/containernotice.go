package corevms

import "path/filepath"

// The operators told of containers put in drives and taken out
// (docs/planning/PHASE-191 - containers and devices.md, Decision 8): an
// OPCOM message to the DISKS and DEVICES operators, as VMS sends a disk
// operator's news, and a record in the operator log. The message names
// the container by the name containers.json gives it, or, for one
// attached by its host path, by the file's name alone, in quotes, since
// an operator terminal may be a remote one with no host access
// (SECURITY.md's S1-10); the log, which is the host user's, has the host
// path too. The texts are govax's own.

// containerClasses are the operator classes a container's news goes to.
const containerClasses = opcClassDisks | opcClassDevices

// ContainerAttached tells the operators that env's process attached the
// container name (host file path) to device (DUA1), write-locked or not.
func (env *Environment) ContainerAttached(device, name, path string, writeLocked bool) {
	how := "attached to"
	if writeLocked {
		how = "attached write-locked to"
	}

	env.containerNews("Container "+shownContainer(name, path)+" "+how+" "+env.fullDeviceName(device), path)
}

// shownContainer is how OPCOM names the container name, host file path:
// its name, or the file's name in quotes when the name is the path.
func shownContainer(name, path string) string {
	if name == path {
		return `"` + filepath.Base(path) + `"`
	}

	return name
}

// ContainerMounted records in the operator log alone that env's process
// attached the container name (host file path) to device for a mount
// (MOUNT/CONTAINER), which ends with the volume's dismount: a mount says
// nothing to the operators' terminals, as VMS's doesn't, but a host
// file reached is recorded, with who reached it (the phase's security
// review, subtask 18).
func (env *Environment) ContainerMounted(device, name, path string) {
	if env.System == nil || env.System.Operator == nil || env.Process == nil {
		return
	}

	lines := []string{"Message " + env.requesterLine(),
		"Container " + shownContainer(name, path) + " attached to " + env.fullDeviceName(device) + " for a mount"}
	if path != "" {
		lines = append(lines, "Host file "+path)
	}

	env.writeOperatorLog(env.opcomBanner(), lines)
}

// ContainerDetached tells the operators that env's process took the
// container name (host file path) out of device's drive.
func (env *Environment) ContainerDetached(device, name, path string) {
	env.containerNews("Container "+shownContainer(name, path)+" detached from "+env.fullDeviceName(device), path)
}

// ContainerNotice tells the operators text, a container's news that
// isn't an attach or a detach: a list that can't be used.
func (env *Environment) ContainerNotice(text string) {
	env.containerNews(text, "")
}

// containerNews sends text as a message from env's user; the log adds
// the host file, path, when it isn't the name already in text.
func (env *Environment) containerNews(text, path string) {
	if env.System == nil || env.System.Operator == nil || env.Process == nil {
		return
	}

	lines := []string{"Message " + env.requesterLine(), text}
	logLines := lines

	if path != "" {
		logLines = append(append([]string(nil), lines...), "Host file "+path)
	}

	env.opcomSendLogged(containerClasses, nil, lines, logLines)
}

// fullDeviceName is device (DUA1) as OPCOM names a device,
// "_NODE$DUA1:".
func (env *Environment) fullDeviceName(device string) string {
	return "_" + env.NodeName + "$" + device + ":"
}
