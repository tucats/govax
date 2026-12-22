package backup

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// vmsJournals are the journals VMS 7.1's BACKUP wrote in testdata/
// inc202's J01: INC202.BJL, two saves appended (a reel's and a disk save
// set's), and BACKUP.BJL, one.
var vmsJournals = filepath.Join("..", "..", "testdata", "inc202", "vax")

// journalTime is the save time a session of data records, the quadword
// after its first save set record's type byte.
func journalTime(t *testing.T, data []byte) uint64 {
	t.Helper()

	// The journal record is 3 bytes and the link byte before it; the
	// save set's link and type follow.
	return binary.LittleEndian.Uint64(data[6:])
}

// TestJournalAsVMS checks that the writer makes VMS's journals byte for
// byte from what they record, and the reader gives back what they
// record.
func TestJournalAsVMS(t *testing.T) {
	t.Parallel()

	vms, err := os.ReadFile(filepath.Join(vmsJournals, "inc202.bjl"))
	if err != nil {
		t.Fatal(err)
	}

	first := NewJournalWriter("J1.BCK", journalTime(t, vms), "FULL01", 1)
	for _, name := range []string{"A1.TXT;1", "ACL.TXT;1", "BIG.DAT;1", "NEW.TXT;1", "V.TXT;3", "V.TXT;2", "V.TXT;1"} {
		first.File("A", name, false)
	}

	made := bytes.Clone(first.Bytes())

	second := NewJournalWriter("J2.BCK", journalTime(t, vms[len(made):]), "", 1)
	second.File("B", "B1.TXT;1", false)
	second.File("B", "CHG.TXT;1", false)
	second.File("B", "NOBAK.TXT;1", true)
	second.File("B", "REN.TXT;1", false)

	made = append(made, second.Bytes()...)

	if !bytes.Equal(made, vms) {
		t.Errorf("INC202.BJL made\n% x\nVMS's\n% x", made, vms)
	}

	sets, err := ReadJournal(vms)
	if err != nil || len(sets) != 2 {
		t.Fatalf("read %d saves, %v", len(sets), err)
	}

	if s := sets[0]; s.Name != "J1.BCK" || len(s.Volumes) != 1 || s.Volumes[0].Label != "FULL01      " || s.Volumes[0].Number != 1 || len(s.Volumes[0].Files) != 7 {
		t.Errorf("J1.BCK read as %+v", s)
	}

	v := sets[1].Volumes[0]
	if sets[1].Name != "J2.BCK" || v.Label != "" || len(v.Files) != 4 || v.Files[2] != (JournalFile{Directory: "B", Name: "NOBAK.TXT;1", HeaderOnly: true}) || v.Files[3].HeaderOnly {
		t.Errorf("J2.BCK read as %+v, files %+v", sets[1], v.Files)
	}

	vms, err = os.ReadFile(filepath.Join(vmsJournals, "backup.bjl"))
	if err != nil {
		t.Fatal(err)
	}

	third := NewJournalWriter("J3.BCK", journalTime(t, vms), "", 1)
	third.File("A.SUB", "S2.TXT;1", false)

	if made := third.Bytes(); !bytes.Equal(made, vms) {
		t.Errorf("BACKUP.BJL made\n% x\nVMS's\n% x", made, vms)
	}
}

// TestJournalVolumesAndDirectories checks a session across directories
// and reels: each directory opened and closed in turn, each volume too.
func TestJournalVolumesAndDirectories(t *testing.T) {
	t.Parallel()

	j := NewJournalWriter("MV.BCK", 42, "MV0001", 1)
	j.File("A", "X.DAT;1", false)
	j.File("A.SUB", "Y.DAT;1", false)
	j.NextVolume("MV0002", 2)
	j.File("A.SUB", "Z.DAT;1", false)

	sets, err := ReadJournal(j.Bytes())
	if err != nil || len(sets) != 1 || len(sets[0].Volumes) != 2 {
		t.Fatalf("read %+v, %v", sets, err)
	}

	one, two := sets[0].Volumes[0], sets[0].Volumes[1]
	if one.Label != "MV0001      " || len(one.Files) != 2 || one.Files[1].Directory != "A.SUB" || two.Number != 2 || len(two.Files) != 1 || two.Files[0].Name != "Z.DAT;1" {
		t.Errorf("volumes %+v and %+v", one, two)
	}
}

// TestJournalDamaged checks that bytes cut short or out of place are
// ErrBadJournal, with the saves read before them.
func TestJournalDamaged(t *testing.T) {
	t.Parallel()

	vms, err := os.ReadFile(filepath.Join(vmsJournals, "inc202.bjl"))
	if err != nil {
		t.Fatal(err)
	}

	if sets, err := ReadJournal(vms[:len(vms)-3]); !errors.Is(err, ErrBadJournal) || len(sets) != 2 {
		t.Errorf("cut short: %d saves, %v", len(sets), err)
	}

	if _, err := ReadJournal([]byte{3, 4, 'X', 'Y', 3}); !errors.Is(err, ErrBadJournal) {
		t.Errorf("a file outside a directory: %v", err)
	}

	if sets, err := ReadJournal(nil); err != nil || len(sets) != 0 {
		t.Errorf("empty: %d saves, %v", len(sets), err)
	}
}

// FuzzReadJournal checks that a journal's reader never panics: BACKUP
// lists a journal a user names.
func FuzzReadJournal(f *testing.F) {
	fuzzSeeds(f, filepath.Join(vmsJournals, "inc202.bjl"), filepath.Join(vmsJournals, "backup.bjl"))

	f.Fuzz(func(_ *testing.T, data []byte) {
		_, _ = ReadJournal(data)
	})
}
