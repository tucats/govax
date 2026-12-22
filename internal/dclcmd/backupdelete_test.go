package dclcmd_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// confirmSystem is a system with [K202] holding six files, as K01's
// [A], the answers to its questions typed from answers, one a line.
func confirmSystem(t *testing.T, answers ...string) *consoletest.System {
	t.Helper()

	s := consoletest.NewSystem(t, nil)

	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[K202]")

	for _, name := range []string{"A1", "ACL", "NEW", "V", "V", "V"} {
		s.WriteText("[K202]"+name+".TXT", name)
	}

	s.Quietly("SET DEFAULT SYS$SYSDEVICE:[000000]")

	s.Console.In = strings.NewReader(strings.Join(answers, "\n") + "\n")

	return s
}

// savedNames are the file names a listing of a save set shows.
func savedNames(listing string) []string {
	var names []string

	for line := range strings.SplitSeq(listing, "\n") {
		if strings.HasPrefix(line, "[") {
			names = append(names, strings.Fields(line)[0])
		}
	}

	return names
}

// TestBackupConfirm: /CONFIRM asks of each file, and only Y or YES
// takes it; N, NO, Q, and ALL pass it over, and Q doesn't end the save,
// as VMS 7.1's BACKUP (testdata/inc202's K01).
func TestBackupConfirm(t *testing.T) {
	t.Parallel()

	s := confirmSystem(t, "Y", "N", "yes", "NO", "Q", "N")

	got := s.Run("BACKUP/CONFIRM/LOG [K202]*.TXT;* CONF.BCK/SAVE_SET")

	for _, name := range []string{"A1.TXT;1", "ACL.TXT;1", "NEW.TXT;1", "V.TXT;3", "V.TXT;2", "V.TXT;1"} {
		if !strings.Contains(got, "[K202]"+name+", copy? (Y or N): ") {
			t.Errorf("not asked of %s:\n%s", name, got)
		}
	}

	if strings.Count(got, "%BACKUP-S-COPIED") != 2 {
		t.Errorf("the save:\n%s", got)
	}

	if names := savedNames(s.Run("BACKUP/LIST CONF.BCK/SAVE_SET")); strings.Join(names, " ") != "[K202]A1.TXT;1 [K202]NEW.TXT;1" {
		t.Errorf("saved %q", names)
	}

	// ALL takes nothing either; with nothing taken, NOFILES.
	s2 := confirmSystem(t, "ALL", "N", "N", "N", "N", "N")

	got = s2.Run("BACKUP/CONFIRM [K202]*.TXT;* CONF2.BCK/SAVE_SET")
	if !strings.Contains(got, "%BACKUP-W-NOFILES, no files selected from") {
		t.Errorf("ALL, then N:\n%s", got)
	}

	if st := strings.TrimSpace(s2.Run(`WRITE SYS$OUTPUT F$FAO("!XL",$STATUS)`)); st != "10A38400" {
		t.Errorf("$STATUS = %s, want 10A38400", st)
	}
}

// TestBackupDelete: /DELETE deletes each file the save took once the
// save set is written, after STARTDELETE and nothing else, even with
// /LOG; with /VERIFY, after the verification pass. DCL refuses it with
// /RECORD and with /COMPARE (testdata/inc202's D01 and E01).
func TestBackupDelete(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)

	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[D202]")
	s.WriteText("[D202]A1.TXT", "a")
	s.WriteText("[D202]B1.TXT", "b")
	s.Quietly("SET DEFAULT SYS$SYSDEVICE:[000000]")

	got := s.Run("BACKUP/DELETE/LOG [D202]*.*;* DEL.BCK/SAVE_SET")
	if !strings.HasSuffix(got, "B1.TXT;1\n%BACKUP-I-STARTDELETE, starting file deletion pass\n") {
		t.Errorf("BACKUP/DELETE/LOG:\n%s", got)
	}

	if got := s.Run("DIRECTORY [D202]"); got != "%DIRECT-W-NOFILES, no files found\n" {
		t.Errorf("after /DELETE: %q", got)
	}

	if names := savedNames(s.Run("BACKUP/LIST DEL.BCK/SAVE_SET")); len(names) != 2 {
		t.Errorf("saved %q", names)
	}

	s.WriteText("[D202]A1.TXT", "a")

	got = s.Run("BACKUP/VERIFY/DELETE [D202]*.*;* DEL2.BCK/SAVE_SET")
	if got != "%BACKUP-I-STARTVERIFY, starting verification pass\n%BACKUP-I-STARTDELETE, starting file deletion pass\n" {
		t.Errorf("BACKUP/VERIFY/DELETE:\n%s", got)
	}

	for _, c := range []struct{ line, element string }{
		{"BACKUP/DELETE/RECORD [D202]*.*;* DEL3.BCK/SAVE_SET", "DELETE"},
		{"BACKUP/RECORD/COMPARE DEL.BCK/SAVE_SET [D202]*.*", "COMPARE"},
		{"BACKUP/DELETE/COMPARE [D202]*.* [.E01]", "COMPARE"},
	} {
		want := "%DCL-W-CONFLICT, illegal combination of command elements - check documentation\n \\" + c.element + "\\\n"
		if got := s.Run(c.line); got != want {
			t.Errorf("%s:\n got %q\nwant %q", c.line, got, want)
		}
	}

	// In a restore, /DELETE is taken and changes nothing.
	if got := s.Run("BACKUP/DELETE DEL.BCK/SAVE_SET [R202]"); got != "" {
		t.Errorf("a restore with /DELETE: %q", got)
	}

	if got := s.Run("DIRECTORY/NOHEADING/NOTRAILING DEL.BCK"); !strings.Contains(got, "DEL.BCK;1") {
		t.Errorf("the save set after a restore with /DELETE: %q", got)
	}
}
