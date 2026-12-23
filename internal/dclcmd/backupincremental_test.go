package dclcmd_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// copiedNames are the files a save's /LOG says it copied, from their
// directories on.
func copiedNames(log string) []string {
	var names []string

	for line := range strings.SplitSeq(log, "\n") {
		if name, ok := strings.CutPrefix(line, "%BACKUP-S-COPIED, copied "); ok {
			names = append(names, name[strings.IndexAny(name, "["):])
		}
	}

	return names
}

// TestBackupSinceBackup: /SINCE=BACKUP takes what changed since its own
// backup date, and /RECORD records directory files too, so a save with
// nothing changed takes only the directories the search walks; a
// directory never backed up, or changed, brings in everything under it,
// as VMS 7.1's did (testdata/inc202's N01 to N04).
func TestBackupSinceBackup(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)

	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[N202.SUB]", "CREATE/DIRECTORY SYS$SYSDEVICE:[N202Y]")

	for _, name := range []string{"[N202]A.TXT", "[N202]R.TXT", "[N202]P.TXT", "[N202.SUB]S.TXT"} {
		s.WriteText(name, "text")
	}

	s.Quietly("SET DEFAULT SYS$SYSDEVICE:[000000]")

	save := func(line string, want ...string) {
		t.Helper()

		got := s.Run(line)
		if names := copiedNames(got); !slices.Equal(names, want) {
			t.Errorf("%s: copied %q, want %q:\n%s", line, names, want, got)
		}
	}

	all := []string{"[N202]A.TXT;1", "[N202]P.TXT;1", "[N202]R.TXT;1", "[N202]SUB.DIR;1", "[N202.SUB]S.TXT;1"}

	// Never backed up: everything.
	save("BACKUP/LOG [N202...]*.*;*/SINCE=BACKUP I0.BCK/SAVE_SET", all...)
	save("BACKUP/RECORD/LOG [N202...]*.*;* I1.BCK/SAVE_SET", all...)

	if got := s.Run("DIRECTORY/DATE=BACKUP/NOHEADING/NOTRAILING [N202]SUB.DIR"); strings.Contains(got, "No backup") {
		t.Errorf("/RECORD left a directory file unrecorded: %q", got)
	}

	// Nothing changed: the directory file the search walks, alone.
	save("BACKUP/LOG [N202...]*.*;*/SINCE=BACKUP I2.BCK/SAVE_SET", "[N202]SUB.DIR;1")

	// A new directory, a file renamed away, a protection changed, a new
	// file in [N202.SUB]: the changed ones, and the new directory. They
	// change after a WAIT: a file's dates are the system's time, which
	// counts instructions here and stands still through a command govax
	// carries out in Go, and a file revised at its backup date itself
	// isn't later than it.
	s.Quietly("WAIT 00:00:00.05")
	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[N202.NEWD]", "RENAME [N202]R.TXT [N202Y]R.TXT",
		"SET SECURITY/PROTECTION=(W:R) [N202]P.TXT")
	s.WriteText("[N202.SUB]T.TXT", "new")

	save("BACKUP/RECORD/LOG [N202...]*.*;*/SINCE=BACKUP I3.BCK/SAVE_SET",
		"[N202]NEWD.DIR;1", "[N202]P.TXT;1", "[N202]SUB.DIR;1", "[N202.SUB]T.TXT;1")

	// A directory whose file has no backup date takes everything under
	// it, a file just recorded too (N04).
	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[N202.NEWD.DEEP]")
	s.WriteText("[N202.NEWD.DEEP]F1.TXT", "f1")
	s.WriteText("[N202.NEWD.DEEP]F2.TXT", "f2")
	s.Run("BACKUP/RECORD [N202.NEWD.DEEP]F1.TXT I4.BCK/SAVE_SET")

	got := s.Run("BACKUP/LOG [N202...]*.*;*/SINCE=BACKUP I5.BCK/SAVE_SET")
	for _, want := range []string{"[N202.NEWD.DEEP]F1.TXT;1", "[N202.NEWD.DEEP]F2.TXT;1"} {
		if !slices.Contains(copiedNames(got), want) {
			t.Errorf("under a directory never backed up, %s not saved:\n%s", want, got)
		}
	}

	if slices.Contains(copiedNames(got), "[N202]A.TXT;1") {
		t.Errorf("a file unchanged outside the new directory was saved:\n%s", got)
	}
}

// TestBackupFast: /FAST saves what the same save without it saves, in
// the same order, with /SINCE=BACKUP too, and a restore takes it, as
// VMS 7.1's did (testdata/inc202's F01).
func TestBackupFast(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)

	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[F202.SUB]")
	s.WriteText("[F202]A.TXT", "a")
	s.WriteText("[F202.SUB]B.TXT", "b")
	s.Quietly("SET DEFAULT SYS$SYSDEVICE:[000000]")

	for _, since := range []string{"", "/SINCE=BACKUP"} {
		plain := s.Run("BACKUP/LOG [F202...]*.*;*" + since + " P.BCK/SAVE_SET")
		fast := s.Run("BACKUP/FAST/LOG [F202...]*.*;*" + since + " F.BCK/SAVE_SET")

		if plain != fast || plain == "" {
			t.Errorf("%s: /FAST saved\n%s\nwithout it\n%s", since, fast, plain)
		}
	}

	if got := s.Run("BACKUP/FAST F.BCK/SAVE_SET [R202...]"); got != "" {
		t.Errorf("a restore with /FAST: %q", got)
	}

	if got := s.Run("DIRECTORY/NOHEADING/NOTRAILING [R202...]*.TXT"); !strings.Contains(got, "B.TXT;1") {
		t.Errorf("the restore with /FAST restored %q", got)
	}
}
