package mountrtl_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/corevms"
)

// TestImagesInstalled: STARTUP.COM installs MOUNTSHR and DISMNTSHR as
// VMS 7.1 had them (testdata/mnt193's A01): both protected, DISMNTSHR
// /NOPURGE.
func TestImagesInstalled(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)

	for name, want := range map[string]string{
		"MOUNTSHR":  "   MOUNTSHR;1       Open Hdr Shar     Prot Lnkbl \n",
		"DISMNTSHR": "   DISMNTSHR;1      Open Hdr Shar     Prot Lnkbl                Nopurg \n",
	} {
		if got := s.Run("INSTALL LIST SYS$SHARE:" + name); !strings.Contains(got, want) {
			t.Errorf("INSTALL LIST %s:\n%s\nwant a line %q", name, got, want)
		}
	}
}

// TestProgramLinksServices: a program calling $MOUNT and $DISMOU links
// against the two images, as one VMS's LINK made would (the map names
// both), and its calls reach the images' routines.
func TestProgramLinksServices(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)

	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[M193]", "SET DEFAULT SYS$SYSDEVICE:[M193]")
	s.WriteText("[M193]M193.MAR",
		"	.TITLE	M193",
		"	.PSECT	DATA,NOEXE,WRT,LONG",
		"ITEMS:	.LONG	0",
		"DEV:	.ASCID	/DUA9:/",
		"	.PSECT	CODE,EXE,NOWRT",
		"	.ENTRY	START, ^M<>",
		"	$DISMOU_S DEVNAM=DEV",
		"	$MOUNT_S ITMLST=ITEMS",
		"	RET",
		"	.END	START")
	s.Quietly("MACRO/NOLIST M193", "LINK/MAP/FULL M193")

	mapText := s.Run("TYPE M193.MAP")
	for _, image := range []string{"MOUNTSHR", "DISMNTSHR"} {
		if !strings.Contains(mapText, image) {
			t.Errorf("the map doesn't name %s:\n%s", image, mapText)
		}
	}

	// Both calls reach the services: $DISMOU of DUA9: returns NOSUCHDEV,
	// and $MOUNT of an empty item list BADPARAM, the program's status.
	if got := s.Run("RUN M193"); !strings.Contains(got, "%MOUNT-F-BADPARAM") {
		t.Errorf("RUN M193:\n%s", got)
	}
}

// TestEngineThroughSystem: the System carries the console's mount
// engine (corevms.VolumeServices), which $MOUNT and $DISMOU call, and it
// answers for the calling process with a condition value.
func TestEngineThroughSystem(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	env := s.Console.RTL

	if env.Volumes == nil {
		t.Fatal("the System has no mount engine")
	}

	cases := []struct {
		what  string
		items corevms.MountItems
		want  uint32
	}{
		{"no label", corevms.MountItems{Devices: []string{"DUA9:"}, Flags: 4}, 0x00720014},
		{"no such drive", corevms.MountItems{Devices: []string{"DUA9:"}, Labels: []string{"WORK"}, Flags: 4}, 0x0072090C},
	}

	for _, c := range cases {
		if got, _ := env.Volumes.Mount(env, c.items); got != c.want {
			t.Errorf("%s: %%X%08X, want %%X%08X", c.what, got, c.want)
		}
	}

	if got := env.Volumes.Dismount(env, "DUA9:", 0); got&1 != 0 {
		t.Errorf("dismount of DUA9: %%X%08X, want a failure", got)
	}
}
