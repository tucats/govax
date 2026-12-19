package mountcmd_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/anldisk/damage"
	"github.com/tucats/govax/internal/console/consoletest"
)

// TestImagesRun: MOUNT and DISMOUNT are VMOUNT.EXE and DISMOUNT.EXE on
// the system volume, which DCL runs for the commands. Each case is a
// command at a fresh govax, what it writes, and the $STATUS it leaves.
func TestImagesRun(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)

	// The images are what the system volume has, and what DCL runs.
	if got := s.Run("DIRECTORY/NOHEADING/NOTRAILING SYS$SYSTEM:VMOUNT.EXE,DISMOUNT.EXE"); !strings.Contains(got, "VMOUNT.EXE") ||
		!strings.Contains(got, "DISMOUNT.EXE") {
		t.Fatalf("the images aren't in SYS$SYSTEM:\n%s", got)
	}

	// A container: GOVAX$MOUNT_CONTAINER in MOUNTSHR mounts it, whatever
	// its label when none is given.
	path := filepath.Join(t.TempDir(), "scr193.dsk")
	if err := damage.BuildSample(path, "SCR193"); err != nil {
		t.Fatal(err)
	}

	got := s.Run(`MOUNT/CONTAINER="` + path + `" DUA3:`)
	if !strings.Contains(got, "%MOUNT-I-MOUNTED, SCR193 mounted on _") {
		t.Errorf("MOUNT/CONTAINER:\n%s", got)
	}

	status(t, s, "MOUNT/CONTAINER", "%X00000001")

	if _, mounted := s.Console.Mounts.Lookup("DUA3"); !mounted {
		t.Fatal("MOUNT/CONTAINER: DUA3 isn't mounted")
	}

	got = s.Run("DISMOUNT DUA3:")
	if strings.TrimSpace(got) != "" {
		t.Errorf("DISMOUNT DUA3:\n%s", got)
	}

	status(t, s, "DISMOUNT", "%X00000001")

	if _, mounted := s.Console.Mounts.Lookup("DUA3"); mounted {
		t.Error("DISMOUNT: DUA3 is still mounted")
	}

	// A drive with no label given, in a procedure: MOUNT asks only at a
	// terminal, so it ends with CLI's INSFPRM, as VMS's MOUNT does
	// (testdata/mnt191's B09); its status is $STATUS.
	s.Quietly("CREATE/DIRECTORY DUA0:[M193]")
	s.WriteText("[M193]NOLABEL.COM", "$ SET NOON", "$ MOUNT DUA7:", "$ SHOW SYMBOL $STATUS")

	got = s.Run("@DUA0:[M193]NOLABEL")
	if !strings.Contains(got, "INSFPRM") || !strings.Contains(got, `"%X00038048"`) {
		t.Errorf("MOUNT DUA7: in a procedure:\n%s", got)
	}

	// A mount that would ask the operators needs TMPMBX or PRMMBX, for
	// the reply's mailbox: without them it is MOUNT's NOPRIV, no request
	// made (testdata/mnt193b's G08).
	s.Quietly("SET PROCESS/PRIVILEGES=(NOTMPMBX,NOPRMMBX)")

	got = s.Run("MOUNT DUA6: SCR193")
	if !strings.Contains(got, "%MOUNT-F-NOPRIV, insufficient privilege") || strings.Contains(got, "OPRQST") {
		t.Errorf("MOUNT DUA6: without TMPMBX:\n%s", got)
	}

	status(t, s, "MOUNT without TMPMBX", "%X10720024")
	s.Quietly("SET PROCESS/PRIVILEGES=(TMPMBX,PRMMBX)")

	// /OWNER_UIC and /PROTECTION, read by the image into $MOUNT's items.
	// The RAM disk MDA4:, its first mount giving it a volume.
	if got = s.Run("DEFINE/DEVICE MDA4 /MAXBLOCK=2000"); !strings.Contains(got, "RAMDISK") {
		t.Fatalf("DEFINE/DEVICE MDA4: %s", got)
	}

	s.Quietly("MOUNT/NOLOG MDA4: OWNED", "DISMOUNT MDA4:")

	got = s.Run("MOUNT/OWNER_UIC=[200,201]/PROTECTION=(S:RWED,O:RWED,G:RE) MDA4: OWNED")
	if !strings.Contains(got, "%MOUNT-I-MOUNTED, OWNED mounted on _") {
		t.Errorf("MOUNT/OWNER_UIC:\n%s", got)
	}

	got = s.Run("SHOW DEVICE/FULL MDA4:")
	if !strings.Contains(got, "[200,201]") || !strings.Contains(got, "S:RWCD,O:RWCD,G:RC,W") {
		t.Errorf("SHOW DEVICE/FULL MDA4:\n%s", got)
	}

	// A volume's letters, C in place of a file's E (the VOLUME class's
	// access names; testdata/vol194's D02 found them refused).
	s.Quietly("DISMOUNT MDA4:")

	got = s.Run("MOUNT/PROTECTION=(S:RWCD,O:RWCD,G:RWCD,W:R) MDA4: OWNED")
	if !strings.Contains(got, "%MOUNT-I-MOUNTED, OWNED mounted on _") {
		t.Errorf("MOUNT/PROTECTION=(...,W:R):\n%s", got)
	}

	got = s.Run("SHOW DEVICE/FULL MDA4:")
	if !strings.Contains(got, "S:RWCD,O:RWCD,G:RWCD,W:R") {
		t.Errorf("SHOW DEVICE/FULL MDA4: after /PROTECTION=(...,W:R):\n%s", got)
	}

	s.Quietly("DISMOUNT MDA4:")

	got = s.Run("MOUNT/PROTECTION=(S:RWXD) MDA4: OWNED")
	if !strings.Contains(got, "%MOUNT-F-BADPARAM") {
		t.Errorf("MOUNT/PROTECTION=(S:RWXD):\n%s", got)
	}

	// An owner the image can't read is MOUNT's BADPARAM.
	got = s.Run("MOUNT/OWNER_UIC=[9999,1] MDA4: OWNED")
	if !strings.Contains(got, "%MOUNT-F-BADPARAM") {
		t.Errorf("MOUNT/OWNER_UIC=[9999,1]:\n%s", got)
	}
}

// status checks the $STATUS a command left.
func status(t *testing.T, s *consoletest.System, what, want string) {
	t.Helper()

	if got := s.Run("SHOW SYMBOL $STATUS"); !strings.Contains(got, `"`+want+`"`) {
		t.Errorf("%s: $STATUS %s, want %s", what, strings.TrimSpace(got), want)
	}
}
