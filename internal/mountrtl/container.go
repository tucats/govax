package mountrtl

import (
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/librtl"
	"github.com/tucats/govax/internal/vmserrors"
)

// mountContainer is GOVAX$MOUNT_CONTAINER(itmlst, container), govax's own
// entry of MOUNTSHR (docs/planning/PHASE-193 - mount services.md,
// Decision 3): a $MOUNT of the item list at argv[0] with the container
// the descriptor at argv[1] names put in the drive for the mount, as
// MOUNT/CONTAINER does. VMOUNT.EXE calls it for /CONTAINER, finding it
// with LIB$FIND_IMAGE_SYMBOL, so that the image runs on VMS too, where
// MOUNTSHR hasn't it.
//
// SYS$MOUNT's item list has no item for a host file, so only this
// routine reaches one, and it asks what SYSMAN's CONTAINER ATTACH asks
// (OPER, then the root's container list or the host's gate,
// dclcmd/containers.go). The label may be left out: the container's
// volume is mounted whatever its label, as MOUNT/CONTAINER's is. The
// item list's rules and statuses are SYS$MOUNT's, MNT$M_MESSAGE's
// included; a container's mount never waits for an operator.
func mountContainer(env *corevms.Environment, argv []uint32) (uint32, error) {
	var list uint32
	if len(argv) > 0 {
		list = argv[0]
	}

	if env.System == nil || env.System.Volumes == nil {
		return report(env, 0, vmserrors.MOUNT_BADPARAM), nil
	}

	items, status := decodeMountItems(env, list)

	if status == 0 {
		status = containerName(env, argv, &items)
	}

	if status == 0 {
		status = checkMountItems(items, false, false)
	}

	if status != 0 {
		return report(env, items.Flags, status), nil
	}

	status, pending := env.System.Volumes.Mount(env, items)
	if pending != nil {
		// A container's mount doesn't ask the operators for a volume; one
		// that would is given up.
		pending.Cancel()

		return report(env, items.Flags, vmserrors.MOUNT_BADPARAM), nil
	}

	return status, nil
}

// containerName reads the container's name, the descriptor at argv[1],
// into items: MOUNT's ACCVIO when it can't be read, BADPARAM when there
// is none or it is blank.
func containerName(env *corevms.Environment, argv []uint32, items *corevms.MountItems) uint32 {
	if len(argv) < 2 || argv[1] == 0 {
		return vmserrors.MOUNT_BADPARAM
	}

	name, err := librtl.ReadString(env, argv[1])
	if err != nil {
		return vmserrors.MOUNT_ACCVIO
	}

	if items.Container = trimBlanks(name); items.Container == "" {
		return vmserrors.MOUNT_BADPARAM
	}

	return 0
}

// trimBlanks is s without its leading and trailing blanks: a PL/I
// program's fixed-length string is padded with them.
func trimBlanks(s string) string {
	start, end := 0, len(s)

	for start < end && s[start] == ' ' {
		start++
	}

	for end > start && s[end-1] == ' ' {
		end--
	}

	return s[start:end]
}
