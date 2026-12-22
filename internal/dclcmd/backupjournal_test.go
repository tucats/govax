package dclcmd_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/rms"
)

// journalBody is a journal listing without its first two lines, whose
// second has the time of the listing.
func journalBody(t *testing.T, listing string) string {
	t.Helper()

	lines := strings.SplitN(listing, "\n", 3)
	if len(lines) < 3 || lines[0] != "Listing of BACKUP journal" || !strings.HasPrefix(lines[1], "Journal file ") {
		t.Fatalf("not a journal listing:\n%s", listing)
	}

	return lines[2]
}

// TestBackupJournal follows testdata/inc202's J01 and E01: saves to a
// reel and to disk save sets recorded in a journal and the default
// journal, the listings and their selections, the journal's file, a
// listing of a save set with /JOURNAL, and a journal that isn't there.
func TestBackupJournal(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)

	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[J202.A.SUB]", "CREATE/DIRECTORY SYS$SYSDEVICE:[J202.B]")

	for _, name := range []string{"[J202.A]A1.TXT", "[J202.A]BIG.DAT", "[J202.A]V.TXT", "[J202.A]V.TXT", "[J202.A.SUB]S2.TXT",
		"[J202.B]B1.TXT", "[J202.B]NOBAK.TXT"} {
		s.WriteText(name, "text")
	}

	s.Quietly("SET FILE/NOBACKUP SYS$SYSDEVICE:[J202.B]NOBAK.TXT", "SET DEFAULT SYS$SYSDEVICE:[J202]")
	initializedReel(t, s, "MUA0", "FULL01", "")

	got := s.Run("BACKUP/JOURNAL=INC202.BJL/LOG [.A]*.*;* MUA0:J1.BCK/REWIND/LABEL=FULL01")
	// The reel's MOUNTED, then JOURNAL before the files.
	if lines := strings.Split(got, "\n"); len(lines) < 2 || !strings.HasPrefix(lines[1], "%BACKUP-I-JOURNAL, journaling to ") || !strings.HasSuffix(lines[1], "[J202]INC202.BJL;1") {
		t.Errorf("the save to the reel:\n%s", got)
	}

	if got := s.Run("BACKUP/JOURNAL=INC202.BJL [.B]*.*;* J2.BCK/SAVE_SET"); !strings.HasPrefix(got, "%BACKUP-I-NOBACKUP, ") || strings.Contains(got, "JOURNAL") {
		t.Errorf("the save to J2.BCK, without /LOG:\n%s", got)
	}

	s.Quietly("BACKUP/JOURNAL [.A.SUB]*.*;* J3.BCK/SAVE_SET")

	j1 := `
Save set J1.BCK created on `
	j1Files := `Volume number 1, volume label FULL01      
    [J202.A]A1.TXT;1
    [J202.A]BIG.DAT;1
    [J202.A]V.TXT;2
    [J202.A]V.TXT;1
`
	j2Files := `Volume number 1, volume label unknown     
    [J202.B]B1.TXT;1
    [J202.B]NOBAK.TXT;1 file header only
`
	end := "\nEnd of BACKUP journal\r\n\n"

	// The save sets' times vary: each "created on" line is checked for
	// its form and left out.
	strip := func(body string) string {
		var out []string

		for line := range strings.SplitSeq(body, "\n") {
			if before, _, ok := strings.Cut(line, " created on "); ok {
				line = before + " created on "
			}

			out = append(out, line)
		}

		return strings.Join(out, "\n")
	}

	list := func(line, want string) {
		t.Helper()

		if got := strip(journalBody(t, s.Run(line))); got != want {
			t.Errorf("%s:\n%q\nwant\n%q", line, got, want)
		}
	}

	both := j1 + "\n" + j1Files + "\nSave set J2.BCK created on \n" + j2Files + end
	list("BACKUP/LIST/JOURNAL=INC202.BJL", both)
	list("BACKUP/LIST/JOURNAL=INC202.BJL/SELECT=[J202.B]*.*", "\nSave set J2.BCK created on \n"+j2Files+end)
	list("BACKUP/LIST/JOURNAL=INC202.BJL/EXCLUDE=*.TXT", j1+"\nVolume number 1, volume label FULL01      \n    [J202.A]BIG.DAT;1\n"+end)
	list("BACKUP/LIST/JOURNAL=INC202.BJL/SINCE=TODAY", both)
	list("BACKUP/LIST/JOURNAL=INC202.BJL/BEFORE=TODAY", end)
	list("BACKUP/LIST/JOURNAL", "\nSave set J3.BCK created on \nVolume number 1, volume label unknown     \n    [J202.A.SUB]S2.TXT;1\n"+end)

	if got := s.Run("BACKUP/LIST=JLIST.LIS/JOURNAL=INC202.BJL"); got != "" {
		t.Errorf("/LIST=JLIST.LIS: %q", got)
	}

	if got := strip(journalBody(t, s.Run("TYPE JLIST.LIS"))); got != both {
		t.Errorf("JLIST.LIS:\n%q", got)
	}

	full := s.Run("DIRECTORY/SIZE=ALL/FULL INC202.BJL")
	for _, want := range []string{"Size:            1/", "Record format:      Fixed length 512 byte records", "Record attributes:  None", " (2)\n"} {
		if !strings.Contains(full, want) {
			t.Errorf("INC202.BJL's DIRECTORY/FULL has no %q:\n%s", want, full)
		}
	}

	// With an input, /LIST lists the save set (E01).
	if got := s.Run("BACKUP/JOURNAL/LIST J2.BCK/SAVE_SET"); !strings.HasPrefix(got, "Listing of save set(s)") {
		t.Errorf("/JOURNAL/LIST of a save set:\n%s", got)
	}

	if got := s.Run("BACKUP/LIST/JOURNAL=NONE"); !strings.HasPrefix(got, "%BACKUP-F-OPENIN, error opening ") || !strings.Contains(got, "NONE.BJL;") || !strings.Contains(got, "-RMS-E-FNF") {
		t.Errorf("a journal that isn't there:\n%s", got)
	}
}

// TestBackupJournalFromVMS lists the journal VMS 7.1's BACKUP wrote in
// testdata/inc202's J01, INC202.BJL, as VMS listed it: the save sets'
// times are in the journal.
func TestBackupJournalFromVMS(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[J202V]", "SET DEFAULT SYS$SYSDEVICE:[J202V]")

	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "inc202", "vax", "inc202.bjl"))
	if err != nil {
		t.Fatal(err)
	}

	cs := s.Console.Commands().ContainerSession

	loc, err := cs.LocateOutput("INC202.BJL", false)
	if err != nil {
		t.Fatal(err)
	}

	out, err := cs.CreateSaveSet(loc, rms.SaveSetOptions{BlockSize: 512})
	if err != nil {
		t.Fatal(err)
	}

	if err := out.Finish(data); err != nil {
		t.Fatal(err)
	}

	want := `
Save set J1.BCK created on 22-DEC-2026 06:50:55.09
Volume number 1, volume label FULL01      
    [A]A1.TXT;1
    [A]ACL.TXT;1
    [A]BIG.DAT;1
    [A]NEW.TXT;1
    [A]V.TXT;3
    [A]V.TXT;2
    [A]V.TXT;1

Save set J2.BCK created on 22-DEC-2026 06:50:58.87
Volume number 1, volume label unknown     
    [B]B1.TXT;1
    [B]CHG.TXT;1
    [B]NOBAK.TXT;1 file header only
    [B]REN.TXT;1

End of BACKUP journal` + "\r\n\n"

	if got := journalBody(t, s.Run("BACKUP/LIST/JOURNAL=INC202")); got != want {
		t.Errorf("VMS's INC202.BJL listed as\n%q\nwant\n%q", got, want)
	}

	// A save appends its session to VMS's journal, which lists both.
	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[J202V.C]")
	s.WriteText("[J202V.C]C.TXT", "c")
	s.Quietly("BACKUP/JOURNAL=INC202 [.C]C.TXT J4.BCK/SAVE_SET")

	got := journalBody(t, s.Run("BACKUP/LIST/JOURNAL=INC202"))
	if !strings.HasPrefix(got, strings.TrimSuffix(want, "\nEnd of BACKUP journal\r\n\n")) || !strings.Contains(got, "\n    [J202V.C]C.TXT;1\n\nEnd of BACKUP journal") {
		t.Errorf("VMS's journal appended to:\n%s", got)
	}
}

// TestSetFileNoBackup checks SET FILE/NOBACKUP and /BACKUP, the file's
// NOBACKUP mark, as the DCL Dictionary gives them: a save takes the
// file's header alone while it's marked.
func TestSetFileNoBackup(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[NB202]", "SET DEFAULT SYS$SYSDEVICE:[NB202]")
	s.WriteText("[NB202]N.TXT", "n")

	s.Quietly("SET FILE/NOBACKUP N.TXT")

	if got := s.Run("BACKUP N.TXT N1.BCK/SAVE_SET"); !strings.HasPrefix(got, "%BACKUP-I-NOBACKUP, ") {
		t.Errorf("a save of a file marked NOBACKUP: %q", got)
	}

	s.Quietly("SET FILE/BACKUP N.TXT")

	if got := s.Run("BACKUP N.TXT N2.BCK/SAVE_SET"); got != "" {
		t.Errorf("a save of a file marked again: %q", got)
	}

	// /BACKUP is no date for SET FILE: alone it needs no /SINCE.
	if got := s.Run("SET FILE/BACKUP/LOG N.TXT"); strings.Contains(got, "QUALMISS") {
		t.Errorf("SET FILE/BACKUP: %q", got)
	}
}
