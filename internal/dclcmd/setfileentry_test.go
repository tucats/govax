package dclcmd_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/backup"
	"github.com/tucats/govax/internal/console/consoletest"
)

// TestSetFileRemoveEnter: SET FILE/REMOVE takes a file's entry away and
// leaves the file, which an image save then finds as a lost file, as
// testdata/inc202's INC202M.COM made [B]LOST.TXT on VMS 7.1; SET
// FILE/ENTER gives a file another name, and /REMOVE of the alias leaves
// the original (docs/planning/PHASE-202 - image and incremental
// backup.md, subtask 19).
func TestSetFileRemoveEnter(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[E202.A]", "CREATE/DIRECTORY SYS$SYSDEVICE:[E202.B]")
	s.WriteText("[E202.A]KEEP.TXT", "kept")
	s.WriteText("[E202.B]LOST.TXT", "lost")
	s.Quietly("SET DEFAULT SYS$SYSDEVICE:[E202]")

	for _, c := range []struct{ line, want string }{
		// The entry goes, the file stays: DIRECTORY doesn't find it.
		{"SET FILE/REMOVE/LOG [.B]LOST.TXT;1", "%SET-I-REMOVED, SYS$SYSDEVICE:[E202.B]LOST.TXT;1 removed\n"},
		{"DIRECTORY/NOHEAD/NOTRAIL [.B]", "%DIRECT-W-NOFILES, no files found\n"},

		// An alias, then the alias removed: the original stays.
		{"SET FILE/ENTER=[.B]ALIAS.TXT/LOG [.A]KEEP.TXT", "%SET-I-ENTERED, SYS$SYSDEVICE:[E202.A]KEEP.TXT;1 entered as SYS$SYSDEVICE:[E202.B]ALIAS.TXT;1\n"},
		{"TYPE [.B]ALIAS.TXT", "kept\n"},
		{"SET FILE/ENTER=[.B]ALIAS.TXT;1 [.A]KEEP.TXT", "%SET-E-ENTERERR, error entering SYS$SYSDEVICE:[E202.A]KEEP.TXT;1\n-SYSTEM-W-DUPFILENAME, duplicate file name\n"},
		{"SET FILE/REMOVE [.B]ALIAS.TXT;1", ""},
		{"TYPE [.A]KEEP.TXT", "kept\n"},
		{"SET FILE/ENTER=[.NONE]X.TXT [.A]KEEP.TXT", "%SET-E-ENTERERR, error entering SYS$SYSDEVICE:[E202.A]KEEP.TXT;1\n-RMS-E-DNF, directory not found\n"},

		// A reserved file's entry can't be removed.
		{"SET FILE/REMOVE SYS$SYSDEVICE:[000000]BITMAP.SYS;1", "%SET-E-REMERR, error removing SYS$SYSDEVICE:[000000]BITMAP.SYS;1\n-SYSTEM-F-NOPRIV, insufficient privilege or object protection violation\n"},
	} {
		if got := s.Run(c.line); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.line, got, c.want)
		}
	}

	if got := s.Run("SET FILE/REMOVE/ENTER=X.TXT [.A]KEEP.TXT"); !strings.Contains(got, "CONFLICT") {
		t.Errorf("/REMOVE with /ENTER: %q", got)
	}

	if got := s.Run("SET FILE/REMOVE/NOBACKUP [.A]KEEP.TXT"); !strings.Contains(got, "CONFLICT") {
		t.Errorf("/REMOVE with /NOBACKUP: %q", got)
	}
}

// TestSetFileRemoveLost: a file whose only entry SET FILE/REMOVE took
// away loses its back link, as VMS 7.1's did (testdata/inc202's
// LOST.TXT), and an image save finds it as a lost file.
func TestSetFileRemoveLost(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	sourceVolume(t, s)
	s.Quietly("SET FILE/REMOVE DUA2:[A]A1.TXT;1")

	out := filepath.Join(t.TempDir(), "lost.bck")
	if got := s.Run(`BACKUP/IMAGE/LOG DUA2: "` + out + `"/SAVE_SET`); !strings.Contains(got, "%BACKUP-S-COPIED, copied DUA2:[]A1.TXT;1\n%BACKUP-S-COPIED, copied DUA2:[]LOST.TXT;1\n") {
		t.Errorf("the image save:\n%s", got)
	}

	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}

	set, err := backup.Read(bytes.NewReader(data), int64(len(data)), backup.Options{})
	if err != nil {
		t.Fatal(err)
	}

	for _, f := range set.Files {
		if f.Attributes.Name == "[]A1.TXT;1" {
			if f.Attributes.BackLink != [3]uint16{} {
				t.Errorf("A1.TXT's back link: %v", f.Attributes.BackLink)
			}

			return
		}
	}

	t.Errorf("no []A1.TXT;1 in the save set")
}
