package dclcmd_test

import (
	"bytes"
	"encoding/binary"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/ansilabel"
	"github.com/tucats/govax/internal/backup"
	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/rms"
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
// characters (testdata/bck201's W01, W02, W05; docs/planning/PHASE-201
// - BACKUP on tape.md, subtask 2).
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

// backupAsked is what BACKUP says when the reel in MUA0: won't do for
// reason, and asks: MOUNTERR, the reason, and the question, as VMS 7.1
// wrote them (testdata/bck201's W01, W04), the prompt after it.
func backupAsked(reason, question string) string {
	return "%BACKUP-W-MOUNTERR, volume 1 on _GOVAX$MUA0 was not mounted because \n" +
		reason + "\n" + question + "\nBACKUP> "
}

const (
	labelMismatch = " its label does not match the one requested"
	askOverwrite  = " specify option (QUIT, NEW tape or OVERWRITE tape)"
	backupAbort   = "%BACKUP-F-ABORT, operator requested abort on fatal error\n"
)

// TestBackupTapeQuestions: a reel that won't do is MOUNTERR and BACKUP's
// question (testdata/bck201's W01 to W05, W10; docs/planning/PHASE-201
// - BACKUP on tape.md, subtask 3). OVERWRITE without /REWIND appends,
// LABELERR on a blank reel; with /REWIND it begins the reel as the
// label asked for (LBLOVRWRITE, MOUNTED again); QUIT dismounts the tape,
// unloading the reel, and ends with ABORT; a reel not yet expired is
// asked about without OVERWRITE, which is then no answer; with no answer
// to read the answer is QUIT; /IGNORE=LABEL_PROCESSING checks nothing,
// mounting the reel as its own label; /EXACT_ORDER without /LABEL takes
// the reel's label, and with /IGNORE=LABEL_PROCESSING is INCONQUALS.
func TestBackupTapeQuestions(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)

	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[T201]")
	s.WriteText("[T201]A.TXT", "alpha")
	s.Quietly("SET DEFAULT SYS$SYSDEVICE:[T201]")

	status := func() string {
		return strings.TrimSpace(s.Run(`WRITE SYS$OUTPUT F$FAO("!XL",$STATUS)`))
	}

	run := func(line, typed, want, wantStatus string) {
		t.Helper()

		s.Console.In = strings.NewReader(typed)

		if got := s.Run(line); got != want {
			t.Errorf("%s:\n%q\nwant\n%q", line, got, want)
		}

		s.Console.In = nil

		if st := status(); st != wantStatus {
			t.Errorf("%s: $STATUS %s, want %s", line, st, wantStatus)
		}
	}

	mounted := func(label string) string {
		return "%MOUNT-I-MOUNTED, " + label + " mounted on _GOVAX$MUA0:\n"
	}

	// A blank reel: OVERWRITE without /REWIND appends, and finds no ANSI
	// volume (W03); with /REWIND it begins the reel as BCK001.
	path := loadReel(t, s, "MUA0", false)

	run("BACKUP/LOG A.TXT MUA0:A0.BCK/LABEL=BCK001", "OVERWRITE\n",
		mounted("BCK001")+backupAsked(labelMismatch, askOverwrite)+
			"%BACKUP-F-LABELERR, error in tape label processing on MUA0:[000000]A0.BCK;\n"+
			"-BACKUP-F-NOTANSI, tape is not valid ANSI format\n", "10A3810C")

	if labels := reelLabels(t, path); len(labels) != 0 {
		t.Errorf("after OVERWRITE without /REWIND: %q", labels)
	}

	// The tape is still mounted, as VMS's was: no MOUNTED first.
	run("BACKUP A.TXT MUA0:A0.BCK/LABEL=BCK001/REWIND", "OVERWRITE\n",
		backupAsked(labelMismatch, askOverwrite)+
			"%BACKUP-I-LBLOVRWRITE, volume label NON-ANSI     overwritten, new label is BCK001 \n\n"+
			mounted("BCK001"), "10000001")

	if labels := reelLabels(t, path); len(labels) < 2 || !strings.HasPrefix(labels[0], "VOL1BCK001 ") ||
		!strings.HasPrefix(labels[1], "HDR1A0.BCK ") {
		t.Errorf("after OVERWRITE: %q", labels)
	}

	// A name that matches no label, QUIT: the tape dismounted, the reel
	// unloaded.
	run("BACKUP A.TXT MUA0:OTHER.BCK", "QUIT\n", backupAsked(labelMismatch, askOverwrite)+backupAbort, "10A3819C")

	if got := tapeDVI(s, "MUA0", "MNT"); got != "FALSE" {
		t.Errorf("after QUIT: MNT %s", got)
	}

	if _, loaded := s.Console.RTL.Mounts.Tape("MUA0"); loaded {
		t.Error("after QUIT: the reel is still loaded")
	}

	// A reel not yet expired: no OVERWRITE; nothing to read is QUIT.
	path = loadReel(t, s, "MUA0", false)
	mounts := s.Console.RTL.Mounts

	if _, err := mounts.WriteTapeSaveSet("MUA0", rms.TapeSaveSetWrite{
		Name: "EXP.BCK", Rewind: true, Volume: ansilabel.Volume1{ID: "EXP001", Version: '3'},
		Blocks: make([]byte, 2048), BlockSize: 2048, Today: ansilabel.Date{Year: 2099, Day: 1},
	}); err != nil {
		t.Fatal(err)
	}

	unexpired := backupAsked(" its expiration date is in the future", " specify option (QUIT or NEW tape)")

	run("BACKUP A.TXT MUA0:EXP2.BCK/REWIND/LABEL=EXP001", "OVERWRITE\nq\n",
		mounted("EXP001")+unexpired+" specify option (QUIT or NEW tape)\nBACKUP> "+backupAbort, "10A3819C")

	loadAgain := func() {
		t.Helper()

		if _, err := mounts.Attach("MUA0", rms.AttachOptions{Name: path, Path: path, Tape: true, Kind: rms.AttachStanding}); err != nil {
			t.Fatal(err)
		}
	}

	loadAgain()
	run("BACKUP A.TXT MUA0:EXP2.BCK/REWIND/LABEL=EXP001", "", mounted("EXP001")+unexpired+backupAbort, "10A3819C")

	// /IGNORE=LABEL_PROCESSING: the reel mounted as its own label, the
	// one asked for written.
	loadAgain()
	run("BACKUP/IGNORE=LABEL A.TXT MUA0:EXP3.BCK/REWIND/LABEL=EXP002", "", mounted("EXP001"), "10000001")

	if labels := reelLabels(t, path); len(labels) < 2 || !strings.HasPrefix(labels[0], "VOL1EXP002 ") ||
		!strings.HasPrefix(labels[1], "HDR1EXP3.BCK         EXP002") {
		t.Errorf("after /IGNORE=LABEL: %q", labels)
	}

	// /EXACT_ORDER: with /IGNORE=LABEL_PROCESSING, INCONQUALS; without
	// /LABEL, the reel's label taken.
	run("BACKUP/IGNORE=LABEL A.TXT MUA0:EX4.BCK/EXACT_ORDER", "",
		"%BACKUP-F-INCONQUALS, qualifier /EXACT_ORDER contradicts qualifier /IGNORE=LABEL_PROCESSING\n", "10A380E4")
	run("BACKUP A.TXT MUA0:EX3.BCK/EXACT_ORDER", "", "", "10000001")

	hdr1s, _ := reelFiles(t, path)
	if len(hdr1s) != 2 || !strings.HasPrefix(hdr1s[1], "HDR1EX3.BCK          EXP0020001") {
		t.Errorf("after /EXACT_ORDER: %q", hdr1s)
	}
}

// TestBackupTapeOptions: the tape qualifiers on a save to tape, as VMS
// 7.1 carried them out (testdata/bck201's W04 to W06 and W09;
// docs/planning/PHASE-201 - BACKUP on tape.md, subtask 4).
//
//   - /TAPE_EXPIRATION is HDR1's expiration date, and a /REWIND over the
//     save set before then is asked about without OVERWRITE.
//   - /PROTECTION makes a volume begun anew a protected one, VOL1's
//     protected form and a VOL2 with /BY_OWNER's UIC; /BY_OWNER is the
//     drive's owner UIC while BACKUP's mount stands; /DENSITY is taken,
//     6250 and 1600 alike, and a density that isn't one is INVQUAVAL.
//   - /BLOCK_SIZE is rounded up to a whole number of 512-byte blocks, at
//     most 65024; 2047 and 65536 are INVQUAVAL, %X10A38064.
//   - /RELEASE_TAPE dismounts the tape and unloads the reel after the
//     save, the drive deallocated.
func TestBackupTapeOptions(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)

	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[T201]")
	s.WriteText("[T201]A.TXT", "alpha")
	s.Quietly("SET DEFAULT SYS$SYSDEVICE:[T201]")

	status := func() string {
		return strings.TrimSpace(s.Run(`WRITE SYS$OUTPUT F$FAO("!XL",$STATUS)`))
	}

	// run types line, answering its questions with typed, and checks that
	// its output has want in it and its $STATUS is wantStatus.
	run := func(line, typed, want, wantStatus string) {
		t.Helper()

		s.Console.In = strings.NewReader(typed)

		if got := s.Run(line); !strings.Contains(got, want) {
			t.Errorf("%s:\n%q\nwant it to have\n%q", line, got, want)
		}

		s.Console.In = nil

		if st := status(); st != wantStatus {
			t.Errorf("%s: $STATUS %s, want %s", line, st, wantStatus)
		}
	}

	// /TAPE_EXPIRATION, in MUA0:.
	expiry := loadReel(t, s, "MUA0", false)

	// The date is one that no run of the test will have passed.
	run("BACKUP A.TXT MUA0:EXP.BCK/REWIND/LABEL=EXP001/TAPE_EXPIRATION=30-JUN-2095", "OVERWRITE\n", "LBLOVRWRITE", "10000001")

	if labels := reelLabels(t, expiry); len(labels) < 2 || labels[1][47:53] != "095181" {
		t.Errorf("HDR1's expiration: %q", labels)
	}

	run("BACKUP A.TXT MUA0:EXP2.BCK/REWIND/LABEL=EXP001", "QUIT\n",
		"its expiration date is in the future\n specify option (QUIT or NEW tape)\nBACKUP> ", "10A3819C")

	// /PROTECTION, /BY_OWNER, and /DENSITY, in MUA1:.
	prot := loadReel(t, s, "MUA1", false)

	run("BACKUP A.TXT MUA1:PROT.BCK/REWIND/LABEL=PROT01/PROTECTION=(S:RWED,O:RWED,G:RE,W)/BY_OWNER=[200,201]/DENSITY=6250",
		"OVERWRITE\n", "new label is PROT01 \n", "10000001")
	run("BACKUP A.TXT MUA1:PROT2.BCK/LABEL=PROT01/DENSITY=1600", "", "", "10000001")

	if got := tapeDVI(s, "MUA1", "OWNUIC"); got != "[200,201]" {
		t.Errorf("OWNUIC %s, want [200,201]", got)
	}

	labels := reelLabels(t, prot)
	if len(labels) < 3 || labels[0] != "VOL1PROT011             DECFILE11A                                             4" ||
		!strings.HasPrefix(labels[1], "VOL2D%C000200A00201 ") || labels[2][53] != ' ' {
		t.Errorf("the protected volume's labels: %q", labels)
	}

	run("BACKUP A.TXT MUA1:PROT3.BCK/LABEL=PROT01/DENSITY=999", "",
		"%BACKUP-F-INVQUAVAL, value '999' invalid for /DENSITY qualifier", "10A38064")

	// /BLOCK_SIZE, in MUA2:.
	blocks := loadReel(t, s, "MUA2", false)

	run("BACKUP A.TXT MUA2:B1.BCK/REWIND/LABEL=BLK001/BLOCK_SIZE=10000", "OVERWRITE\n", "LBLOVRWRITE", "10000001")
	run("BACKUP A.TXT MUA2:B3.BCK/LABEL=BLK001/BLOCK_SIZE=65535/GROUP_SIZE=0/NOCRC", "", "", "10000001")

	for _, n := range []string{"2047", "65536"} {
		run("BACKUP A.TXT MUA2:B4.BCK/LABEL=BLK001/BLOCK_SIZE="+n, "",
			"%BACKUP-F-INVQUAVAL, value '"+n+"' invalid for /BLOCK_SIZE qualifier", "10A38064")
	}

	var hdr2s []string

	for _, l := range allReelLabels(t, blocks) {
		if strings.HasPrefix(l, "HDR2") {
			hdr2s = append(hdr2s, l[:15])
		}
	}

	if want := []string{"HDR2F1024010240", "HDR2F6502465024"}; !slices.Equal(hdr2s, want) {
		t.Errorf("the block sizes: %q, want %q", hdr2s, want)
	}

	// /RELEASE_TAPE, in MUA3:.
	release := loadReel(t, s, "MUA3", false)

	run("BACKUP/RELEASE_TAPE A.TXT MUA3:R.BCK/REWIND/LABEL=REL001", "OVERWRITE\n", "LBLOVRWRITE", "10000001")

	for item, want := range map[string]string{"MNT": "FALSE", "ALL": "FALSE"} {
		if got := tapeDVI(s, "MUA3", item); got != want {
			t.Errorf("after /RELEASE_TAPE: %s %s, want %s", item, got, want)
		}
	}

	if _, loaded := s.Console.RTL.Mounts.Tape("MUA3"); loaded {
		t.Error("after /RELEASE_TAPE: the reel is still loaded")
	}

	if labels := reelLabels(t, release); len(labels) < 2 || !strings.HasPrefix(labels[1], "HDR1R.BCK ") {
		t.Errorf("after /RELEASE_TAPE: %q", labels)
	}
}

// allReelLabels is every label on the reel in path, past its tape marks
// (reelLabels stops at the first): each 80-byte record that begins with
// VOL, HDR, EOF, or EOV.
func allReelLabels(t *testing.T, path string) []string {
	t.Helper()

	image, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	var labels []string

	for len(image) >= 4 {
		n := int(image[0]) | int(image[1])<<8 | int(image[2])<<16
		if n == 0 {
			image = image[4:] // a tape mark

			continue
		}

		if len(image) < 8+n {
			break
		}

		if r := string(image[4 : 4+n]); n == 80 && strings.ContainsAny(r[:1], "VHE") {
			labels = append(labels, r)
		}

		image = image[8+n+n&1:]
	}

	return labels
}

// TestBackupFromTape: listings, restores, and compares of save sets on
// tape, as VMS 7.1's BACKUP read them (testdata/bck201's R01 and R02,
// and its first run's listing of a blank reel; docs/planning/PHASE-201 -
// BACKUP on tape.md, subtask 5). BACKUP mounts the reel as its own
// label, the listing's heading first; the drive alone lists the first
// save set, a wildcard every one, a name the one by it; without /REWIND the search goes forward
// from where the tape is, so a save set already passed is OPENIN and
// NOSUCHFILE, as one that isn't there is; a restore and a compare take
// the save set named; and a blank reel is LABELERR and NOTANSI.
func TestBackupFromTape(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)

	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[T201]")
	s.WriteText("[T201]A.TXT", "alpha")
	s.WriteText("[T201]B.TXT", "bravo")
	s.Quietly("SET DEFAULT SYS$SYSDEVICE:[T201]")

	status := func() string {
		return strings.TrimSpace(s.Run(`WRITE SYS$OUTPUT F$FAO("!XL",$STATUS)`))
	}

	// run types line and checks that its output has each of wants, in
	// order, and that its $STATUS is wantStatus.
	run := func(line, wantStatus string, wants ...string) string {
		t.Helper()

		got := s.Run(line)
		rest := got

		for _, w := range wants {
			i := strings.Index(rest, w)
			if i < 0 {
				t.Errorf("%s:\n%s\nwant it to have\n%q", line, got, w)

				break
			}

			rest = rest[i+len(w):]
		}

		if st := status(); st != wantStatus {
			t.Errorf("%s: $STATUS %s, want %s", line, st, wantStatus)
		}

		return got
	}

	loadReel(t, s, "MUA0", false)

	s.Console.In = strings.NewReader("OVERWRITE\n")
	run("BACKUP A.TXT,B.TXT MUA0:A1.BCK/REWIND/LABEL=BCK001", "10000001", "LBLOVRWRITE")
	s.Console.In = nil
	run("BACKUP B.TXT MUA0:A2.BCK/LABEL=BCK001", "10000001")
	run("DISMOUNT/NOUNLOAD MUA0:", "00000001")

	heading := "Listing of save set(s)\n\n"

	got := run("BACKUP/LIST MUA0:/REWIND", "10000001",
		heading+"%MOUNT-I-MOUNTED, BCK001 mounted on _GOVAX$MUA0:\nSave set:          A1.BCK\n",
		"[T201]A.TXT;1", "[T201]B.TXT;1", "Total of 2 files", "End of save set\r\n")

	if strings.Count(got, "Save set:") != 1 {
		t.Errorf("the drive's listing:\n%s", got)
	}

	got = run("BACKUP/LIST MUA0:A2.BCK/REWIND", "10000001", heading+"Save set:          A2.BCK\n")
	if strings.Contains(got, "A1.BCK") || strings.Contains(got, "MOUNTED") {
		t.Errorf("A2.BCK's listing:\n%s", got)
	}

	openIn := func(name string) string {
		return heading + "%BACKUP-F-OPENIN, error opening MUA0:[000000]" + name + "; as input\n" +
			"-SYSTEM-W-NOSUCHFILE, no such file\n"
	}

	run("BACKUP/LIST MUA0:A1.BCK", "10A3800C", openIn("A1.BCK"))
	run("BACKUP/LIST MUA0:NOSUCH.BCK/REWIND", "10A3800C", openIn("NOSUCH.BCK"))
	run("BACKUP/LIST MUA0:*.BCK/REWIND", "10000001", "Save set:          A1.BCK\n", "Save set:          A2.BCK\n")

	// A restore, whole and with /SELECT, and compares.
	s.Quietly("CREATE/DIRECTORY [.R]")
	run("BACKUP/LOG MUA0:A1.BCK/REWIND [.R]", "10000001",
		"%BACKUP-S-CREATED, created SYS$SYSDEVICE:[T201.R]A.TXT;1\n", "%BACKUP-S-CREATED, created SYS$SYSDEVICE:[T201.R]B.TXT;1\n")

	if got := s.Run("TYPE [.R]A.TXT"); !strings.Contains(got, "alpha") {
		t.Errorf("the restored A.TXT: %q", got)
	}

	s.Quietly("CREATE/DIRECTORY [.RB]")
	got = run("BACKUP/LOG MUA0:A1.BCK/REWIND/SELECT=B.TXT [.RB]", "10000001", "created SYS$SYSDEVICE:[T201.RB]B.TXT;1\n")
	if strings.Contains(got, "A.TXT") {
		t.Errorf("/SELECT=B.TXT restored more:\n%s", got)
	}

	run("BACKUP/COMPARE/LOG MUA0:A1.BCK/REWIND []", "10000001",
		"%BACKUP-S-COMPARED, compared SYS$SYSDEVICE:[T201]A.TXT;1\n", "%BACKUP-S-COMPARED, compared SYS$SYSDEVICE:[T201]B.TXT;1\n")

	// A copy changed, the old version purged, as R02 changed it.
	s.WriteText("[T201.R]A.TXT", "changed")
	s.Quietly("PURGE [.R]A.TXT")
	s.Quietly("RENAME [.R]A.TXT;* [.R]A.TXT;1")
	run("BACKUP/COMPARE MUA0:A1.BCK/REWIND [.R]", "10A38272", "%BACKUP-E-VERIFYERR, verification error for block 1 of SYS$SYSDEVICE:[T201.R]A.TXT;")

	// A blank reel.
	loadReel(t, s, "MUA1", false)
	run("BACKUP/LIST MUA1:/REWIND", "10A3810C",
		heading+"%MOUNT-I-MOUNTED,  mounted on _GOVAX$MUA1:\n"+
			"%BACKUP-F-LABELERR, error in tape label processing on MUA1:[000000].;\n"+
			"-BACKUP-F-NOTANSI, tape is not valid ANSI format\n")
}
