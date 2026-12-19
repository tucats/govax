package mountrtl

import (
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/vmserrors"
)

// TestCheckMountItems: the item list's own rules, in VMS 7.1's statuses
// (testdata/mnt193's C and D cases), before anything about the device is
// asked.
func TestCheckMountItems(t *testing.T) {
	t.Parallel()

	dev := []string{"DUA2:"}
	label := []string{"SCR191"}
	codes := func(names ...string) []uint16 {
		var out []uint16
		for _, n := range names {
			out = append(out, itemCode(n))
		}

		return out
	}
	flags := func(names ...string) uint32 {
		var f uint32
		for _, n := range names {
			f |= mountFlag(n)
		}

		return f
	}

	cases := []struct {
		what  string
		items corevms.MountItems
		want  uint32
	}{
		{"a plain mount", corevms.MountItems{Devices: dev, Labels: label}, 0},
		{"no DEVNAM (C02)", corevms.MountItems{Labels: label}, vmserrors.MOUNT_BADPARAM},
		{"no VOLNAM", corevms.MountItems{Devices: dev}, vmserrors.MOUNT_BADPARAM},
		{"no VOLNAM, OVR_IDENT", corevms.MountItems{Devices: dev, Flags: flags("OVR_IDENT")}, 0},
		{"no VOLNAM, GROUP: BADPARAM before NOGRPNAM", corevms.MountItems{Devices: dev, Flags: flags("GROUP")}, vmserrors.MOUNT_BADPARAM},
		{"OVR_IDENT and SHARE", corevms.MountItems{Devices: dev, Flags: flags("OVR_IDENT", "SHARE")}, vmserrors.MOUNT_CONFQUAL},
		{"OVR_IDENT and SYSTEM", corevms.MountItems{Devices: dev, Flags: flags("OVR_IDENT", "SYSTEM")}, vmserrors.MOUNT_CONFQUAL},
		{"two devices, one label", corevms.MountItems{Devices: []string{"DUA2:", "DUA3:"}, Labels: label}, vmserrors.MOUNT_DEVCOUNT},
		{"two devices, two labels", corevms.MountItems{Devices: []string{"DUA2:", "DUA3:"}, Labels: []string{"A", "B"}}, vmserrors.MOUNT_NOTVOLSET},
		{"SHAMEM alone", corevms.MountItems{Devices: dev, Labels: label, Items: codes("SHAMEM")}, vmserrors.MOUNT_BADPARAM},
		{"SHANAM and SHAMEM", corevms.MountItems{Devices: dev, Labels: label, Items: codes("SHANAM", "SHAMEM")}, vmserrors.MOUNT_DEVCOUNT},
		{"BLOCKSIZE", corevms.MountItems{Devices: dev, Labels: label, Items: codes("BLOCKSIZE")}, vmserrors.MOUNT_ILLOPT},
		{"RECORDSIZ", corevms.MountItems{Devices: dev, Labels: label, Items: codes("RECORDSIZ")}, vmserrors.MOUNT_ILLOPT},
		{"DENSITY", corevms.MountItems{Devices: dev, Labels: label, Items: codes("DENSITY")}, vmserrors.MOUNT_ILLQUAL},
		{"NOLABEL", corevms.MountItems{Devices: dev, Labels: label, Flags: flags("NOLABEL")}, vmserrors.MOUNT_ILLOPT},
		{"FOREIGN", corevms.MountItems{Devices: dev, Labels: label, Flags: flags("FOREIGN")}, vmserrors.MOUNT_ILLOPT},
		{"VOLSET, the volume's own label", corevms.MountItems{Devices: dev, Labels: label, VolumeSet: "SCR191"}, vmserrors.MOUNT_DUPVOLNAM},
		{"VOLSET, another name", corevms.MountItems{Devices: dev, Labels: label, VolumeSet: "SET1"}, vmserrors.MOUNT_ILLOPT},
		{"the OPER items, the engine's", corevms.MountItems{Devices: dev, Labels: label, Items: codes("WINDOW", "QUOTA")}, 0},
	}

	for _, c := range cases {
		if got := checkMountItems(c.items, true); got != c.want {
			t.Errorf("%s: %%X%08X, want %%X%08X", c.what, got, c.want)
		}
	}
}

// TestMountStatus: a system condition as $MOUNT returns it, MOUNT's
// facility at severity F (testdata/mnt193's table).
func TestMountStatus(t *testing.T) {
	t.Parallel()

	for ss, want := range map[uint32]uint32{
		0x000C: 0x0072000C, // ACCVIO
		0x0908: 0x0072090C, // NOSUCHDEV
		0x0014: 0x00720014, // BADPARAM
	} {
		if got := mountStatus(ss); got != want {
			t.Errorf("mountStatus(%%X%04X) = %%X%08X, want %%X%08X", ss, got, want)
		}
	}
}
