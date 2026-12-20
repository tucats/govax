package rms

import (
	"testing"

	"github.com/tucats/govax/internal/backup"
	"github.com/tucats/ods2/ondisk"
)

// TestRestoreDirectoryProtection: the directories a restore makes on
// the way to a file take the protection the save set records for the
// file's directory (VMS 7.1: testdata/bck196's C04); under /INTERCHANGE
// the process's default less delete (D09); and with none recorded, what
// the parent passes on (docs/planning/PHASE-196 - save sets from
// elsewhere.md, Decision 12).
func TestRestoreDirectoryProtection(t *testing.T) {
	t.Parallel()

	s := newRestoreSession(t, 4000, 1)
	set := readSaveSet(t, "b69.bck")
	saved := savedFile(t, set, "[B69.SUB1]A.TXT;1")

	if !saved.Recorded(backup.AttrDirProtection) {
		t.Fatal("b69.bck records no directory protection for [B69.SUB1]A.TXT")
	}

	// protectionOf is a directory file's protection, as a save finds it.
	protectionOf := func(name string) uint16 {
		t.Helper()

		var p uint16

		found := false

		err := s.SaveSearch(name, func(f *SaveFile) error {
			p, found = f.Attributes.Protection, true

			return nil
		})
		if err != nil || !found {
			t.Fatalf("SaveSearch(%s): %v", name, err)
		}

		return p
	}

	restore := func(under string, f *backup.File, opts RestoreOptions) {
		t.Helper()

		target, err := s.Locate("DUA1:["+under+".B69.SUB1]A.TXT;1", false)
		if err != nil {
			t.Fatal(err)
		}

		if _, err := s.RestoreFile(target, f, opts); err != nil {
			t.Fatalf("RestoreFile under [%s]: %v", under, err)
		}
	}

	// A recorded protection no parent would pass on: (S:RWED,O:RWED,G,W).
	const recorded = 0xFF00

	marked := *saved
	marked.DirProtection = recorded
	restore("R1", &marked, RestoreOptions{})

	for _, dir := range []string{"DUA1:[000000]R1.DIR;1", "DUA1:[R1]B69.DIR;1", "DUA1:[R1.B69]SUB1.DIR;1"} {
		if got := protectionOf(dir); got != recorded {
			t.Errorf("%s: protection %#04x, want the recorded %#04x", dir, got, recorded)
		}
	}

	// /INTERCHANGE: the process's default, less delete.
	restore("R2", &marked, RestoreOptions{Interchange: true})

	want := uint16(s.Identity().DefaultProtection) | ondisk.ProtectionNoDeleteAll
	if got := protectionOf("DUA1:[R2.B69]SUB1.DIR;1"); got != want {
		t.Errorf("under /INTERCHANGE: protection %#04x, want %#04x", got, want)
	}

	// Nothing recorded: the parent's, less delete.
	bare := *saved
	bare.List = nil
	restore("R3", &bare, RestoreOptions{})

	if got, parent := protectionOf("DUA1:[R3]B69.DIR;1"), protectionOf("DUA1:[000000]R3.DIR;1"); got != parent|ondisk.ProtectionNoDeleteAll || got == recorded {
		t.Errorf("with no recorded protection: %#04x, want the parent's %#04x less delete", got, parent)
	}
}
