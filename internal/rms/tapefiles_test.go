package rms

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/ansilabel"
	"github.com/tucats/ods2/ondisk"
)

// The utilities' side of a labeled tape (tapefiles.go, tapetype.go,
// tapecopy.go).

// tapeSession is a Session over a table with a labeled, mounted blank
// reel in MUA0:.
func tapeSession(t *testing.T) *Session {
	t.Helper()

	mt, _, _ := labeledUnit(t, "UTIL01", ansilabel.Date{Year: 2026, Day: 354}, TapeMount{})

	return &Session{Mounts: mt}
}

// writeText writes lines as a variable-length, carriage-return file on
// s's tape.
func writeText(t *testing.T, s *Session, name string, version int, lines ...string) {
	t.Helper()

	records := make([][]byte, len(lines))
	for i, l := range lines {
		records[i] = []byte(l)
	}

	w := TapeWrite{Name: name, Version: version, Attributes: fatOf(ondisk.RecordFormatVariable, 2, 0), NoExpiration: true}
	if _, err := s.WriteTapeFile("MUA0", w, records); err != nil {
		t.Fatal(err)
	}
}

// TestTapeNameOf: a name on a drive with a labeled mount is a tape
// name, split; one on another device, or a drive with nothing mounted,
// isn't.
func TestTapeNameOf(t *testing.T) {
	t.Parallel()

	s := tapeSession(t)

	n, ok := s.TapeNameOf("mua0:[]v.txt;3")
	if !ok || n.Device != "MUA0" || n.Shown != "MUA0:" || n.File() != "V.TXT" || n.Version != "3" || !n.HasVersion {
		t.Errorf("mua0:[]v.txt;3: %+v %v", n, ok)
	}

	if n.Spec("V.TXT", 3) != "MUA0:[]V.TXT;3" {
		t.Errorf("Spec %q", n.Spec("V.TXT", 3))
	}

	if n, ok := s.TapeNameOf("_GOVAX$MUA0:*.*"); !ok || !n.Wild() || n.HasVersion {
		t.Errorf("_GOVAX$MUA0:*.*: %+v %v", n, ok)
	}

	for _, text := range []string{"MUA1:V.TXT", "DUA0:[X]V.TXT", "V.TXT"} {
		if _, ok := s.TapeNameOf(text); ok {
			t.Errorf("%s is a tape name", text)
		}
	}

	if loc, err := s.Side("MUA0:V.TXT", false); err != nil || !loc.Tape || loc.Host {
		t.Errorf("Side: %+v %v", loc, err)
	}
}

// TestTapeFilesChosen: the list of a tape's files has each one's
// attributes and EOF1's block count. A search (a wildcard, or ;*) gives
// every match from the file the tape is at round to it again, and
// leaves the tape there; a lookup without one gives the first match from
// there (no version or ;0 any version, ;n that one) and leaves the tape
// at it, as VMS 7.1's searches of a tape did (testdata/rms200's C02);
// nothing is a *NotFoundError.
func TestTapeFilesChosen(t *testing.T) {
	t.Parallel()

	s := tapeSession(t)
	writeText(t, s, "V.TXT", 0, "one")
	writeText(t, s, "W.TXT", 0, strings.Repeat("x", 2000), strings.Repeat("y", 2000))
	writeText(t, s, "V.TXT", 5, "five")

	all, err := s.Mounts.TapeACPFiles("MUA0")
	if err != nil || len(all) != 3 {
		t.Fatalf("%d files, %v", len(all), err)
	}

	if all[1].Name != "W.TXT" || all[1].Blocks != 2 || all[2].Version != 5 || all[0].Attributes.BlockSize != 2048 {
		t.Errorf("files: %+v", all)
	}

	for _, c := range []struct {
		text string
		at   int   // the file the tape is at before
		want []int // the files' places
		next int   // the file it is at after
	}{
		{"MUA0:V.TXT", 4, []int{1}, 1},
		{"MUA0:V.TXT", 2, []int{3}, 3},
		{"MUA0:V.TXT;0", 1, []int{1}, 1},
		{"MUA0:V.TXT;5", 1, []int{3}, 3},
		{"MUA0:V.TXT;*", 4, []int{1, 3}, 4},
		{"MUA0:*.TXT", 2, []int{2, 3, 1}, 2},
		{"MUA0:%.TXT;*", 3, []int{3, 1, 2}, 3},
	} {
		s.Mounts.setTapeNext("MUA0", tapePlace{relative: 1, index: c.at})

		n, _ := s.TapeNameOf(c.text)

		got, err := s.TapeFiles(n)
		if err != nil || len(got) != len(c.want) {
			t.Errorf("%s at %d: %+v %v", c.text, c.at, got, err)

			continue
		}

		for i, e := range got {
			if e.Index != c.want[i] {
				t.Errorf("%s at %d: file %d is %d, want %d", c.text, c.at, i, e.Index, c.want[i])
			}
		}

		if next := s.Mounts.tapeNext("MUA0").index; next != c.next {
			t.Errorf("%s at %d: at %d after, want %d", c.text, c.at, next, c.next)
		}
	}

	var notFound *NotFoundError

	for _, text := range []string{"MUA0:V.TXT;2", "MUA0:NONE.TXT", "MUA0:V.TXT;-1"} {
		n, _ := s.TapeNameOf(text)
		if _, err := s.TapeFiles(n); !errors.As(err, &notFound) {
			t.Errorf("%s: %v", text, err)
		}
	}
}

// TestTapeType: TYPE of a tape file shows its records as lines; a
// wildcard, or ";*", heads each file with its name.
func TestTapeType(t *testing.T) {
	t.Parallel()

	s := tapeSession(t)
	writeText(t, s, "A.TXT", 0, "alpha", "", "omega")
	writeText(t, s, "B.TXT", 0, "beta")
	writeText(t, s, "B.TXT", 2, "beta two")

	if got, err := s.Type("MUA0:A.TXT"); err != nil || got != "alpha\n\nomega\n" {
		t.Errorf("A.TXT: %q %v", got, err)
	}

	// From the tape's beginning (TYPE of A.TXT left it after A.TXT):
	// a name without a version matches every version.
	s.Mounts.setTapeNext("MUA0", setStart)

	want := " \nMUA0:[]A.TXT;1\n \nalpha\n\nomega\n \nMUA0:[]B.TXT;1\n \nbeta\n \nMUA0:[]B.TXT;2\n \nbeta two\n"
	if got, err := s.Type("MUA0:*.TXT"); err != nil || got != want {
		t.Errorf("*.TXT: %q %v", got, err)
	}

	want = " \nMUA0:[]B.TXT;1\n \nbeta\n \nMUA0:[]B.TXT;2\n \nbeta two\n"
	if got, err := s.Type("MUA0:B.TXT;*"); err != nil || got != want {
		t.Errorf("B.TXT;*: %q %v", got, err)
	}
}

// TestTapeCopyHost: a host text file copied to a tape is variable-length
// records, a line each, and back to the host the same text; one copied
// /BINARY is fixed 512-byte records, its bytes back whole with the last
// record's zeros; a record too long for the tape's blocks is a
// *TapeWriteError of RMS$_RSZ.
func TestTapeCopyHost(t *testing.T) {
	t.Parallel()

	s := tapeSession(t)
	dir := t.TempDir()

	text := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(text, []byte("one\ntwo\n\nfour\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	bin := filepath.Join(dir, "data.bin")
	if err := os.WriteFile(bin, []byte("0123456789"), 0o600); err != nil {
		t.Fatal(err)
	}

	tape := FileLocation{Tape: true, Name: "MUA0:"}

	for _, path := range []string{text, bin} {
		results, err := s.CopyTape(path, FileLocation{Host: true, Name: path}, "MUA0:", tape, CopyOptions{Binary: path == bin})
		if err != nil || len(results) != 1 || !results[0].RecordCopy {
			t.Fatalf("copy %s: %+v %v", path, results, err)
		}
	}

	n, _ := s.TapeNameOf("MUA0:NOTES.TXT")
	files, _ := s.TapeFiles(n)

	if len(files) != 1 || files[0].Attributes.RecordAttributes[0] != byte(ondisk.RecordFormatVariable) {
		t.Fatalf("NOTES.TXT: %+v", files)
	}

	back := t.TempDir()

	results, err := s.CopyTape("MUA0:*.*", FileLocation{Tape: true, Name: "MUA0:*.*"}, back, FileLocation{Host: true, Name: back}, CopyOptions{})
	if err != nil || len(results) != 2 {
		t.Fatalf("copy back: %+v %v", results, err)
	}

	if got, _ := os.ReadFile(filepath.Join(back, "NOTES.TXT")); string(got) != "one\ntwo\n\nfour\n" {
		t.Errorf("NOTES.TXT back: %q", got)
	}

	want := "0123456789" + strings.Repeat("\x00", 502)
	if got, _ := os.ReadFile(filepath.Join(back, "DATA.BIN")); string(got) != want {
		t.Errorf("DATA.BIN back: %d bytes", len(got))
	}

	long := filepath.Join(dir, "long.txt")
	if err := os.WriteFile(long, []byte(strings.Repeat("z", 2045)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	_, err = s.CopyTape(long, FileLocation{Host: true, Name: long}, "MUA0:", tape, CopyOptions{})

	var werr *TapeWriteError
	if !errors.As(err, &werr) || werr.Status() != rmsRecordSize || werr.Spec != "MUA0:[]LONG.TXT;0" {
		t.Errorf("long.txt: %v", err)
	}
}

// TestTapeFileAttributes: a disk file's attributes become a tape
// file's as VMS 7.1's COPY wrote HDR3 (testdata/tp197's files.tap):
// the end of file EFBLK 1, the rest kept.
func TestTapeFileAttributes(t *testing.T) {
	t.Parallel()

	disk := ondisk.RecAttr{
		Format: ondisk.RecordFormatVariable, RecordSize: 462, HighestBlock: 3, EndOfFileBlock: 2,
		FirstFreeByte: 100, MaxRecordSize: 0, DefaultExtend: 20,
	}

	var fat [32]byte
	copy(fat[:], ondisk.EncodeRecAttr(disk))

	// TPVAL.OBJ's HDR3.
	want := []byte{2, 0, 0xCE, 1, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0x14, 0}

	if got := tapeFileAttributes(fat); string(got[:20]) != string(want) {
		t.Errorf("% x\nwant\n% x", got[:20], want)
	}
}

// TestTapeSearchParse: F$SEARCH's Search finds a tape's files in the
// tape's order, named with "[]"; nothing found is no names; F$PARSE's
// Parse takes a tape name apart by its syntax, as VMS 7.1's F$PARSE of
// MUA0:[]T.TXT;1 gave MUA0:, the default directory, T, .TXT, ;1
// (testdata/rms200's C08).
func TestTapeSearchParse(t *testing.T) {
	t.Parallel()

	s := tapeSession(t)
	writeText(t, s, "A.TXT", 0, "alpha")
	writeText(t, s, "B.DAT", 0, "beta")
	s.Mounts.setTapeNext("MUA0", setStart)

	if got, err := s.Search("MUA0:*.*;*"); err != nil || strings.Join(got, ",") != "MUA0:[]A.TXT;1,MUA0:[]B.DAT;1" {
		t.Errorf("*.*;*: %q %v", got, err)
	}

	if got, err := s.Search("MUA0:NONE.TXT"); err != nil || len(got) != 0 {
		t.Errorf("NONE.TXT: %q %v", got, err)
	}

	p, found, err := s.Parse("MUA0:[]A.TXT;1", "", "", false, false)
	if err != nil || !found || p.Device != "MUA0:" || p.Name != "A" || p.Type != ".TXT" || p.Version != ";1" {
		t.Errorf("Parse: %+v %v %v", p, found, err)
	}
}
