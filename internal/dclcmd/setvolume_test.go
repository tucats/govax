package dclcmd_test

import (
	"strings"
	"testing"

	"github.com/tucats/ods2/ondisk"
)

// TestSetVolume: SET VOLUME's qualifiers each reach the home block, the
// defaults VMS 7.1 gave a qualifier without its value, and SHOW
// DEVICE/FULL's lines for the characteristics (testdata/vol194's B
// cases; docs/planning/PHASE-194 - SET VOLUME.md).
func TestSetVolume(t *testing.T) {
	t.Parallel()

	s := labelSystem(t)

	if got := s.Run("MOUNT/SYSTEM DUA2: SCR191"); !strings.Contains(got, "mounted on _") {
		t.Fatalf("MOUNT: %s", got)
	}

	// Nothing to change, no /LOG: silent.
	if got := s.Run("SET VOLUME DUA2:"); got != "" {
		t.Errorf("SET VOLUME DUA2: said %q", got)
	}

	if got := s.Run("SET VOLUME/LOG DUA2:"); got != "%SET-I-MODIFIED, _DUA2: modified\n" {
		t.Errorf("SET VOLUME/LOG: %q", got)
	}

	for _, line := range []string{
		"SET VOLUME/EXTENSION=20/WINDOWS=20/ACCESSED=10 DUA2:",
		"SET VOLUME/LABEL=scr194x/USER_NAME=PROBE DUA2:",
		"SET VOLUME/OWNER_UIC=[200,201] DUA2:",
		"SET VOLUME/PROTECTION=(G:RW,W:R)/FILE_PROTECTION=(W) DUA2:",
		"SET VOLUME/RETENTION=3-/DATA_CHECK=READ/ERASE_ON_DELETE/NOHIGHWATER_MARKING DUA2:",
	} {
		if got := s.Run(line); got != "" {
			t.Errorf("%s: %q", line, got)
		}
	}

	home, err := s.Console.Mounts.VolumeHomeBlock("DUA2")
	if err != nil {
		t.Fatal(err)
	}

	week := int64(7 * 24 * 3600 * 10_000_000)
	day := week / 7

	checks := []struct {
		name      string
		got, want any
	}{
		{"extension", home.DefaultExtendSize, uint16(20)},
		{"windows", home.WindowSize, uint8(20)},
		{"accessed", home.DirectoryPreAccessLimit, uint8(10)},
		{"label", strings.TrimSpace(home.VolumeName), "SCR194X"},
		{"user name", strings.TrimSpace(home.OwnerName), "PROBE"},
		{"owner", home.VolumeOwner, ondisk.Uic{Group: 0o200, Member: 0o201}},
		{"protection", home.Protection, uint16(0xEC00)},
		// =READ adds the read check to the volume's (B09: %X0002 then
		// %X0003); this one had none.
		{"characteristics", home.VolumeCharacteristics,
			uint16(ondisk.VchReadCheck | ondisk.VchErase | ondisk.VchNoHighWater)},
		// RETENTION=3- gives a maximum of 6 days (twice, under min + 7d);
		// both are delta times, negative.
		{"retain min", int64(home.RetentionMin), -3 * day},
		{"retain max", int64(home.RetentionMax), -6 * day},
	}

	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s: %v, want %v", c.name, c.got, c.want)
		}
	}

	show := s.Run("SHOW DEVICE/FULL DUA2:")
	for _, want := range []string{
		"mounted, data check on reads, file-oriented device,",
		`Volume label           "SCR194X"`,
		"Min ret. period  3-00:00:00.00    Max ret. period  6-00:00:00.00",
		"erase on delete",
	} {
		if !strings.Contains(strings.Join(strings.Fields(show), " "), strings.Join(strings.Fields(want), " ")) {
			t.Errorf("SHOW DEVICE/FULL lacks %q:\n%s", want, show)
		}
	}

	if strings.Contains(show, "high-water") {
		t.Errorf("SHOW DEVICE/FULL shows high-water marking after /NOHIGHWATER:\n%s", show)
	}

	// The mount's own state: shown, then gone at the next mount.
	s.Run("SET VOLUME/NOMOUNT_VERIFICATION/SUBSYSTEM/NOUNLOAD DUA2:")

	show = strings.Join(strings.Fields(s.Run("SHOW DEVICE/FULL DUA2:")), " ")
	if strings.Contains(show, "mount verification") || !strings.Contains(show, "protected subsystems enabled, do not unload on dismount") {
		t.Errorf("SHOW DEVICE/FULL after the mount's changes:\n%s", show)
	}

	// The label at the next mount is the new one (H01).
	s.Run("SET VOLUME/LABEL=SCR191/RETENTION=0/NODATA_CHECK DUA2:")
	s.Run("DISMOUNT/NOUNLOAD DUA2:")

	if got := s.Run("MOUNT/SYSTEM DUA2: SCR191"); !strings.Contains(got, "mounted on _") {
		t.Fatalf("MOUNT again: %s", got)
	}

	show = strings.Join(strings.Fields(s.Run("SHOW DEVICE/FULL DUA2:")), " ")
	if !strings.Contains(show, "subject to mount verification") || strings.Contains(show, "protected subsystems") ||
		strings.Contains(show, "ret. period") || strings.Contains(show, "data check") {
		t.Errorf("SHOW DEVICE/FULL at the next mount:\n%s", show)
	}
}

// TestSetVolumeMessages: SET VOLUME's refusals and statuses, as VMS 7.1
// gave them (testdata/vol194's B01, B05 to B07, and C01).
func TestSetVolumeMessages(t *testing.T) {
	t.Parallel()

	s := labelSystem(t)
	s.Run("MOUNT/SYSTEM DUA2: SCR191")

	cases := []struct {
		line, want, status string
	}{
		{"SET VOLUME/LABEL=ABCDEFGHIJKLM DUA2:",
			"%SET-E-SYNTAX, error parsing 'ABCDEFGHIJKLM'\n", "%X107710FA"},
		{"SET VOLUME/EXTENSION=65536 DUA2:",
			"%SET-E-SYNTAX, error parsing '65536'\n-SET-E-VALERR, specified value is out of legal range\n", ""},
		{"SET VOLUME/WINDOWS=6 DUA2:",
			"%SET-E-SYNTAX, error parsing '6'\n-SET-E-VALERR, specified value is out of legal range\n", ""},
		{"SET VOLUME/EXTENSION=6/LOG DUA3:",
			"%SET-E-NOTMOD, DUA3: not modified\n-SYSTEM-F-DEVNOTMOUNT, device is not mounted\n", "%X10778122"},
		{"SET VOLUME/EXTENSION=6/LOG DUA9:",
			"%SYSTEM-W-NOSUCHDEV, no such device available\n%SET-E-NOTMOD, DUA9: not modified\n-SYSTEM-F-DEVNOTMOUNT, device is not mounted\n", ""},
		{"SET VOLUME/EXTENSION=6/LOG NL:",
			"%SET-E-NOTMOD, NL: not modified\n-SYSTEM-F-DEVNOTMOUNT, device is not mounted\n", ""},
		{"SET VOLUME/EXTENSION=7/LOG DUA2:,DUA3:",
			"%SET-I-MODIFIED, _DUA2: modified\n%SET-E-NOTMOD, DUA3: not modified\n-SYSTEM-F-DEVNOTMOUNT, device is not mounted\n", "%X107781AB"},
		{"SET VOLUME/EXTENSION=8/LOG DUA3:,DUA2:",
			"%SET-E-NOTMOD, DUA3: not modified\n-SYSTEM-F-DEVNOTMOUNT, device is not mounted\n%SET-I-MODIFIED, _DUA2: modified\n", "%X10778122"},
	}

	for _, c := range cases {
		if got := s.Run(c.line); got != c.want {
			t.Errorf("%s:\n%q\nwant\n%q", c.line, got, c.want)
		}

		if c.status == "" {
			continue
		}

		if got := s.Run("SHOW SYMBOL $STATUS"); !strings.Contains(got, `"`+c.status+`"`) {
			t.Errorf("%s: %s", c.line, got)
		}
	}

	// A volume mounted /NOWRITE can't be changed (B14).
	s.Run("DISMOUNT/NOUNLOAD DUA2:")
	s.Run("MOUNT/SYSTEM/NOWRITE DUA2: SCR191")

	want := "%SET-E-NOTSET, error modifying _DUA2:\n-RMS-E-WLK, device currently write locked\n"
	if got := s.Run("SET VOLUME/EXTENSION=9 DUA2:"); got != want {
		t.Errorf("SET VOLUME of a /NOWRITE volume:\n%q\nwant\n%q", got, want)
	}
}
