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
		{"FOREIGN", corevms.MountItems{Devices: dev, Labels: label, Flags: flags("FOREIGN")}, 0},
		{"FOREIGN, no label", corevms.MountItems{Devices: dev, Flags: flags("FOREIGN")}, 0},
		{"VOLSET, the volume's own label", corevms.MountItems{Devices: dev, Labels: label, VolumeSet: "SCR191"}, vmserrors.MOUNT_DUPVOLNAM},
		{"VOLSET, another name", corevms.MountItems{Devices: dev, Labels: label, VolumeSet: "SET1"}, vmserrors.MOUNT_ILLOPT},
		{"the OPER items, the engine's", corevms.MountItems{Devices: dev, Labels: label, Items: codes("WINDOW", "QUOTA")}, 0},
	}

	for _, c := range cases {
		if got := checkMountItems(c.items, true, false); got != c.want {
			t.Errorf("%s: %%X%08X, want %%X%08X", c.what, got, c.want)
		}
	}

	// A tape drive takes a volume set's labels; a disk drive doesn't, and
	// two drives for one set aren't yet supported (docs/planning/
	// PHASE-200 - RMS and DCL on tape.md, subtask 9b).
	tape := []string{"MUA1:"}
	for _, c := range []struct {
		what  string
		items corevms.MountItems
		want  uint32
	}{
		{"a tape, two labels", corevms.MountItems{Devices: tape, Labels: []string{"RMS201", "RMS202"}}, 0},
		{"a tape, two labels, INIT_CONT", corevms.MountItems{Devices: tape, Labels: []string{"RMS201", "RMS202"}, Flags: flags("INIT_CONT")}, 0},
		{"two tapes, two labels", corevms.MountItems{Devices: []string{"MUA1:", "MUA2:"}, Labels: []string{"A", "B"}}, vmserrors.MOUNT_NOTVOLSET},
	} {
		if got := checkMountItems(c.items, true, true); got != c.want {
			t.Errorf("%s: %%X%08X, want %%X%08X", c.what, got, c.want)
		}
	}

	if got := checkMountItems(corevms.MountItems{Devices: dev, Labels: []string{"A", "B"}}, true, false); got != vmserrors.MOUNT_NOTVOLSET {
		t.Errorf("a disk, two labels: %%X%08X, want NOTVOLSET", got)
	}
}

// TestUnnamedItemCodes: the item codes $MNTDEF leaves unnamed, each
// given as a longword of 0 beside DEVNAM, VOLNAM, and NOASSIST, and what
// VMS 7.1's $MOUNT answered (testdata/mnt193b's N01). A code the table
// doesn't have is BADPARAM when the list is decoded.
func TestUnnamedItemCodes(t *testing.T) {
	t.Parallel()

	want := map[uint16]uint32{
		0x13: vmserrors.MOUNT_BADPARAM, 0x15: vmserrors.MOUNT_BADPARAM,
		0x16: vmserrors.MOUNT_BADPARAM, 0x17: vmserrors.MOUNT_BADPARAM,
		0x18: vmserrors.MOUNT_ILLQUAL, 0x1D: vmserrors.MOUNT_BADPARAM,
		0x1E: vmserrors.MOUNT_CONFQUAL, 0x1F: vmserrors.MOUNT_ILLQUAL,
		0x20: vmserrors.MOUNT_ILLQUAL, 0x21: vmserrors.MOUNT_ILLQUAL,
		0x22: vmserrors.MOUNT_CONFQUAL, 0x23: vmserrors.MOUNT_ILLQUAL,
		0x24: vmserrors.MOUNT_ILLOPT, 0x25: vmserrors.MOUNT_CONFQUAL,
		0x26: vmserrors.MOUNT_CONFQUAL, 0x27: vmserrors.MOUNT_BADPARAM,
		0x28: vmserrors.MOUNT_ILLOPT, 0x2A: vmserrors.MOUNT_ILLOPT,
	}

	for code, status := range want {
		if _, known := mountItemRules[code]; !known {
			if status != vmserrors.MOUNT_BADPARAM {
				t.Errorf("item %X: BADPARAM, want %%X%08X", code, status)
			}

			continue
		}

		items := corevms.MountItems{
			Devices: []string{"DUA2:"},
			Labels:  []string{"SCR191"},
			Flags:   mountFlag("NOASSIST"),
			Items:   []uint16{itemCode("DEVNAM"), itemCode("VOLNAM"), itemCode("FLAGS"), code},
		}
		if got := checkMountItems(items, true, false); got != status {
			t.Errorf("item %X: %%X%08X, want %%X%08X", code, got, status)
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
