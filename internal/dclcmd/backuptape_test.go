package dclcmd_test

import (
	"bytes"
	"encoding/binary"
	"os"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/ansilabel"
	"github.com/tucats/govax/internal/backup"
	"github.com/tucats/govax/internal/console/consoletest"
)

// TestBackupTapeQualifiers: on a disk save set the tape qualifiers change
// nothing, /RELEASE_TAPE is BADQUAL, and /BUFFER_COUNT is BUFFQUAL,
// leaving success (testdata/bck196's F01 to F16; docs/planning/
// PHASE-196 - save sets from elsewhere.md, Decision 6).
func TestBackupTapeQualifiers(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)

	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[T196]")
	s.WriteText("[T196]A.TXT", "alpha")
	s.Quietly("SET DEFAULT SYS$SYSDEVICE:[T196]")

	status := func() string {
		return strings.TrimSpace(s.Run(`WRITE SYS$OUTPUT F$FAO("!XL",$STATUS)`))
	}

	for _, line := range []string{
		"BACKUP A.TXT F1.BCK/SAVE_SET/LABEL=(BLISS)",
		"BACKUP/NOASSIST/IGNORE=LABEL A.TXT/REWIND F2.BCK/SAVE_SET",
		"BACKUP A.TXT F3.BCK/SAVE_SET/DENSITY=1600/TAPE_EXPIRATION=1-JAN-2030/MEDIA_FORMAT=COMPACTION/INITIALIZE/NOREWIND/EXACT_ORDER",
	} {
		if got := s.Run(line); got != "" {
			t.Errorf("%s:\n%s", line, got)
		}

		if st := status(); st != "10000001" {
			t.Errorf("%s: $STATUS %s", line, st)
		}
	}

	if got := s.Run("BACKUP/RELEASE_TAPE A.TXT F7.BCK/SAVE_SET"); got != "%BACKUP-F-BADQUAL, qualifier /RELEASE_TAPE is inconsistent with the operation type\n" {
		t.Errorf("/RELEASE_TAPE:\n%s", got)
	}

	if st := status(); st != "10A380EC" {
		t.Errorf("/RELEASE_TAPE: $STATUS %s", st)
	}

	if got := s.Run("DIRECTORY/NOHEAD/NOTRAIL F7.BCK"); !strings.Contains(got, "no files found") && !strings.Contains(got, "FNF") {
		t.Errorf("/RELEASE_TAPE wrote a save set:\n%s", got)
	}

	if got := s.Run("BACKUP/BUFFER_COUNT=3 A.TXT F8.BCK/SAVE_SET"); got != "%BACKUP-I-BUFFQUAL, /BUFFER_COUNT qualifier obsolete - ignored\n" {
		t.Errorf("/BUFFER_COUNT:\n%s", got)
	}

	if st := status(); st != "10000001" {
		t.Errorf("/BUFFER_COUNT: $STATUS %s", st)
	}

	if got := s.Run("BACKUP/LIST/BRIEF F8.BCK/SAVE_SET"); !strings.Contains(got, "A.TXT;1") {
		t.Errorf("/BUFFER_COUNT's save set:\n%s", got)
	}
}

// TestBackupWrittenOn: a save set's summary names the physical device it
// was written on, whatever logical name the output went through (VMS
// 7.1: "_SIMVAX$DUA0:" for testdata/bck196's G196.BCK, made at
// SYS$SYSDEVICE; docs/planning/PHASE-196 - save sets from elsewhere.md,
// subtask 10).
func TestBackupWrittenOn(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)

	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[W196]")
	s.WriteText("[W196]A.TXT", "alpha")
	s.Quietly("BACKUP SYS$SYSDEVICE:[W196]A.TXT SYS$SYSDEVICE:[W196]W.BCK/SAVE_SET")
	s.Quietly("DEFINE W196 SYS$SYSDEVICE:[W196]")
	s.Quietly("BACKUP SYS$SYSDEVICE:[W196]A.TXT W196:V.BCK/SAVE_SET")

	device := strings.TrimSpace(s.Run(`WRITE SYS$OUTPUT F$GETDVI("SYS$SYSDEVICE","FULLDEVNAM")`))
	if !strings.HasPrefix(device, "_") || strings.Contains(device, "SYS$") {
		t.Fatalf("SYS$SYSDEVICE's full name: %q", device)
	}

	for _, set := range []string{"SYS$SYSDEVICE:[W196]W.BCK", "W196:V.BCK"} {
		got := s.Run("BACKUP/LIST " + set + "/SAVE_SET")
		if want := "Written on:        " + device + "\n"; !strings.Contains(got, want) {
			t.Errorf("%s: want %q in:\n%s", set, want, got)
		}
	}
}

// reelFiles are the files on the reel at path: each file's HDR1 label
// and its data records joined, in order.
func reelFiles(t *testing.T, path string) (hdr1s []string, data [][]byte) {
	t.Helper()

	image, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	marks := 0

	for len(image) >= 4 {
		n := int(binary.LittleEndian.Uint32(image) & 0x00FFFFFF)
		if binary.LittleEndian.Uint32(image) == 0xFFFFFFFF {
			break
		}

		if n == 0 {
			marks++
			image = image[4:]

			continue
		}

		record := image[4 : 4+n]
		image = image[8+n+n&1:]

		switch {
		case n == ansilabel.Size && string(record[:4]) == "HDR1":
			hdr1s, data, marks = append(hdr1s, string(record)), append(data, nil), 0
		case marks == 1 && len(data) > 0:
			data[len(data)-1] = append(data[len(data)-1], record...)
		}
	}

	return hdr1s, data
}

// TestBackupSaveToTape: a save to a tape drive is a save set without
// /SAVE_SET; BACKUP mounts the tape foreign as the label it asks for,
// saying so, and leaves it mounted; /REWIND writes the save set as the
// volume's first file, after VOL1 alone, and one without it goes after
// the last; the label is /LABEL's or the save set name's first six
// characters; a reel labeled otherwise is MOUNTERR and ABORT
// (testdata/bck201's W01, W02, W05; docs/planning/PHASE-201 - BACKUP on
// tape.md, subtask 2).
func TestBackupSaveToTape(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)

	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[T201]")
	s.WriteText("[T201]A.TXT", "alpha")
	s.WriteText("[T201]B.TXT", "bravo")
	s.Quietly("SET DEFAULT SYS$SYSDEVICE:[T201]")

	path := initializedReel(t, s, "MUA0", "SAVE01", "")

	status := func() string {
		return strings.TrimSpace(s.Run(`WRITE SYS$OUTPUT F$FAO("!XL",$STATUS)`))
	}

	steps := []struct{ line, want, status string }{
		{"BACKUP A.TXT MUA0:A1.BCK/REWIND/LABEL=SAVE01", "%MOUNT-I-MOUNTED, SAVE01 mounted on _GOVAX$MUA0:\n", "10000001"},
		{"BACKUP B.TXT MUA0:A2.BCK/LABEL=SAVE01", "", "10000001"},
		{"BACKUP A.TXT MUA0:SAVE01X.BCK", "", "10000001"},
		{"BACKUP A.TXT MUA0:OTHER.BCK", "%BACKUP-W-MOUNTERR, volume 1 on _GOVAX$MUA0 was not mounted because\n" +
			" its label does not match the one requested\n" +
			"%BACKUP-F-ABORT, operator requested abort on fatal error\n", "10A3819C"},
	}

	for _, step := range steps {
		if got := s.Run(step.line); got != step.want {
			t.Errorf("%s:\n%s\nwant\n%s", step.line, got, step.want)
		}

		if st := status(); st != step.status {
			t.Errorf("%s: $STATUS %s, want %s", step.line, st, step.status)
		}
	}

	for item, want := range map[string]string{"MNT": "TRUE", "FOR": "TRUE", "ALL": "TRUE", "VOLNAM": "SAVE01"} {
		if got := tapeDVI(s, "MUA0", item); got != want {
			t.Errorf("F$GETDVI(MUA0, %s) %q, want %q", item, got, want)
		}
	}

	if got := strings.TrimSpace(s.Run(`WRITE SYS$OUTPUT F$TRNLNM("TAPE$SAVE01")`)); got != "GOVAX$MUA0:" {
		t.Errorf("TAPE$SAVE01 is %q", got)
	}

	labels := reelLabels(t, path)
	if len(labels) < 3 || labels[0] != "VOL1SAVE01"+strings.Repeat(" ", 69)+"3" {
		t.Fatalf("labels %q", labels)
	}

	hdr1s, data := reelFiles(t, path)
	names := []string{"A1.BCK", "A2.BCK", "SAVE01X.BCK"}

	if len(hdr1s) != len(names) {
		t.Fatalf("%d files on the reel, want %d: %q", len(hdr1s), len(names), hdr1s)
	}

	for i, name := range names {
		h1, err := ansilabel.ParseHeader1([]byte(hdr1s[i]))
		if err != nil {
			t.Fatal(err)
		}

		if h1.FileID != name || h1.FileSet != "SAVE01" || h1.Sequence != i+1 || h1.System != "DECVMSBACKUP" {
			t.Errorf("file %d: HDR1 %q", i+1, hdr1s[i])
		}

		set, err := backup.Read(bytes.NewReader(data[i]), int64(len(data[i])), backup.Options{})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		if set.BlockSize != 8192 || set.Summary.Name != name || set.Summary.Device != "_GOVAX$MUA0:" || len(set.Files) != 1 {
			t.Errorf("%s: block size %d, summary %+v, %d files", name, set.BlockSize, set.Summary, len(set.Files))
		}
	}
}
