package mountrtl_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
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

	// Until $DISMOU is carried out, its stub signals NOTIMPL, naming the
	// service.
	if got := s.Run("RUN M193"); !strings.Contains(got, "NOTIMPL") || !strings.Contains(got, "SYS$DISMOU") {
		t.Errorf("RUN M193:\n%s", got)
	}
}
