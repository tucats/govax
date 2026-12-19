package mountrtl

import (
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/librtl"
)

// ssAccVio is SS$_ACCVIO, $DISMOU's status for a device name it can't
// read (testdata/mnt193's H cases).
const ssAccVio = 0x0000000C

// dismount is SYS$DISMOU(devnam, [flags]) (docs/planning/PHASE-193 -
// mount services.md, Decision 8): the device the descriptor at argv[0]
// names dismounted by the engine (corevms.VolumeServices), with the
// DMT$M_ flags in argv[1]. Its statuses are system services' (SS$_),
// as VMS 7.1's were, except the DISMOUNT facility's it writes itself.
func dismount(env *corevms.Environment, argv []uint32) (uint32, error) {
	if len(argv) == 0 || argv[0] == 0 {
		return ssAccVio, nil
	}

	device, err := librtl.ReadString(env, argv[0])
	if err != nil {
		return ssAccVio, nil
	}

	var flags uint32
	if len(argv) > 1 {
		flags = argv[1]
	}

	if env.System == nil || env.System.Volumes == nil {
		return ssAccVio, nil
	}

	return env.System.Volumes.Dismount(env, device, flags), nil
}
