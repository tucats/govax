package dclcmd_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/ansilabel"
	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/rms"
)

// reelLabels is the 80-byte records at the start of the reel at path, up
// to its first tape mark: its volume labels and the first file's header
// labels.
func reelLabels(t *testing.T, path string) []string {
	t.Helper()

	image, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	var labels []string

	for len(image) >= 4 {
		n := int(image[0]) | int(image[1])<<8 | int(image[2])<<16
		if n == 0 || len(image) < 8+n {
			break
		}

		labels = append(labels, string(image[4:4+n]))
		image = image[8+n+n&1:]
	}

	return labels
}

// TestTapeInitialize: INITIALIZE of a blank reel writes VMS 7.1's labels
// (testdata/tp197's first.tap, today's date in place of its), says
// nothing, counts 18 operations, and leaves the drive at BOT, not
// mounted (docs/planning/PHASE-199 - ANSI tape volumes.md, subtask 2).
func TestTapeInitialize(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	path := loadReel(t, s, "MUA0", false)

	if got := s.Run("INITIALIZE MUA0: first1"); got != "" {
		t.Errorf("INITIALIZE MUA0: FIRST1\n%s", got)
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	want, err := os.ReadFile(filepath.Join("..", "..", "testdata", "tp197", "vax", "first.tap"))
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != len(want) {
		t.Fatalf("INITIALIZE wrote %d bytes, VMS %d", len(got), len(want))
	}

	labels := reelLabels(t, path)
	if len(labels) != 3 || labels[0] != "VOL1FIRST1"+strings.Repeat(" ", 69)+"3" ||
		!strings.HasPrefix(labels[1], "HDR1                 FIRST100010000000100") ||
		!strings.HasPrefix(labels[2], "HDR2F0000000000") {
		t.Errorf("labels %q", labels)
	}

	// The same bytes as VMS's but for the dates (HDR1's and EOF1's).
	masked := func(b []byte) []byte {
		b = append([]byte(nil), b...)
		for _, id := range [][]byte{[]byte("HDR1"), []byte("EOF1")} {
			if i := bytes.Index(b, id); i >= 0 {
				copy(b[i+41:i+53], "dddddddddddd")
			}
		}

		return b
	}

	if !bytes.Equal(masked(got), masked(want)) {
		t.Errorf("INITIALIZE wrote\n%q\nwant\n%q", got, want)
	}

	for _, c := range []struct{ item, want string }{
		{"OPCNT", "%X00000012"},
		{"MNT", "FALSE"},
		{"DEVDEPEND", "%X008105C0"},
	} {
		if got := tapeDVI(s, "MUA0:", c.item); got != c.want {
			t.Errorf("F$GETDVI(MUA0:, %s) = %q, want %q", c.item, got, c.want)
		}
	}
}

// TestTapeInitializeQualifiers: /PROTECTION and /OWNER_UIC write VOL2,
// the group's and world's read and write in it; /INTERCHANGE leaves it
// out;
// /LABEL's options go in VOL1; a label of 7 characters is MTLBLLONG; a
// write-locked reel is WRITLCK; a mounted tape is DEVMOUNT.
func TestTapeInitializeQualifiers(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	path := loadReel(t, s, "MUA0", false)

	if got := s.Run(`INITIALIZE/PROTECTION=(S,O,G:R,W)/OWNER_UIC=[100,4]/LABEL=(OWNER_IDENTIFIER:"ME",VOLUME_ACCESSIBILITY:"A") MUA0: PROT1`); got != "" {
		t.Errorf("INITIALIZE/PROTECTION\n%s", got)
	}

	labels := reelLabels(t, path)
	if len(labels) < 2 {
		t.Fatalf("labels %q", labels)
	}

	vol, err := ansilabel.ParseVolume1([]byte(labels[0]))
	if err != nil || vol.Owner != "ME" || vol.Accessibility != 'A' || vol.Implementation != ansilabel.Implementation {
		t.Errorf("VOL1 %q: %+v, %v", labels[0], vol, err)
	}

	vol2, err := ansilabel.ParseVolume2([]byte(labels[1]))
	if err != nil || vol2.Owner != 0o100<<16|4 || vol2.Protection != 0x3200 {
		t.Errorf("VOL2 %q: %+v, %v", labels[1], vol2, err)
	}

	// The reel now has an accessibility character: INITIALIZE needs
	// /OVERRIDE=ACCESSIBILITY.
	if got := s.Run("INITIALIZE MUA0: NEXT1"); !strings.Contains(got, "%INIT-F-FILACCERR, magnetic tape file access is nonblank") {
		t.Errorf("INITIALIZE over an accessibility character:\n%s", got)
	}

	if got := s.Run("INITIALIZE/INTERCHANGE/PROTECTION=W:R/OVERRIDE=ACCESSIBILITY MUA0: NEXT1"); got != "" {
		t.Errorf("INITIALIZE/INTERCHANGE\n%s", got)
	}

	if labels := reelLabels(t, path); len(labels) < 2 || !strings.HasPrefix(labels[1], "HDR1") {
		t.Errorf("/INTERCHANGE wrote a VOL2: %q", labels)
	}

	if got := s.Run("INITIALIZE MUA0: SEVENCH"); !strings.Contains(got, "%INIT-F-MTLBLLONG") {
		t.Errorf("a label of 7:\n%s", got)
	}

	if got := s.Run("MOUNT/FOREIGN MUA0:"); !strings.Contains(got, "MOUNTED") {
		t.Fatalf("MOUNT/FOREIGN\n%s", got)
	}

	if got := s.Run("INITIALIZE MUA0: X"); !strings.Contains(got, "DEVMOUNT") {
		t.Errorf("INITIALIZE of a mounted tape:\n%s", got)
	}

	loadReel(t, s, "MUA1", true)

	if got := s.Run("INITIALIZE MUA1: X"); !strings.Contains(got, "%INIT-F-WRITLCK") {
		t.Errorf("INITIALIZE of a write-locked reel:\n%s", got)
	}
}

// TestTapeInitializeExpiration: a volume whose first file expires after
// today needs /OVERRIDE=EXPIRATION.
func TestTapeInitializeExpiration(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	loadReel(t, s, "MUA0", false)

	later := ansilabel.Date{Year: 2099, Day: 1}
	if err := s.Console.RTL.Mounts.InitializeTape("MUA0", rms.TapeInitOptions{Label: "KEEP", Today: later}); err != nil {
		t.Fatal(err)
	}

	if got := s.Run("INITIALIZE MUA0: KEEP"); !strings.Contains(got, "%INIT-F-FILNOTEXP") {
		t.Errorf("INITIALIZE of an unexpired volume:\n%s", got)
	}

	if got := s.Run("INITIALIZE/OVERRIDE=EXPIRATION MUA0: KEEP"); got != "" {
		t.Errorf("INITIALIZE/OVERRIDE=EXPIRATION\n%s", got)
	}
}

// TestTapeInitializeAfterForeign: INITIALIZE after a foreign mount gives
// the drive a labeled volume's default buffer size, 2048, and leaves its
// characteristics as the foreign mount's dismount left them, a
// record-oriented device, as VMS 7.1's (testdata/tp197's D03 and I01).
func TestTapeInitializeAfterForeign(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	loadReel(t, s, "MUA0", false)

	s.Run("MOUNT/FOREIGN MUA0:")
	s.Run("DISMOUNT/NOUNLOAD MUA0:")

	if got := tapeDVI(s, "MUA0:", "DEVBUFSIZ"); got != "%X00000200" {
		t.Fatalf("DEVBUFSIZ after the foreign mount = %s", got)
	}

	if got := s.Run("INITIALIZE MUA0: FIRST1"); got != "" {
		t.Errorf("INITIALIZE MUA0: FIRST1\n%s", got)
	}

	for _, c := range []struct{ item, want string }{
		{"DEVBUFSIZ", "%X00000800"},
		{"DEVCHAR", "%X0C444021"},
	} {
		if got := tapeDVI(s, "MUA0:", c.item); got != c.want {
			t.Errorf("F$GETDVI(MUA0:, %s) = %q, want %q", c.item, got, c.want)
		}
	}
}
