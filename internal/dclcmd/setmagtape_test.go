package dclcmd_test

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/rms"
)

// magtapeReel writes the reel testdata/mag202's W01 leaves, in simh's
// format: three files of 16-byte records (seeds %X10, %X11, %X12; %X20,
// %X21; %X30), each record's byte i its seed plus i, then the second
// tape mark that ends the volume. It returns the file's path and the
// offsets just past each tape mark.
func magtapeReel(t *testing.T) (string, []int64) {
	t.Helper()

	var (
		b     bytes.Buffer
		marks []int64
	)

	word := func(n uint32) { _ = binary.Write(&b, binary.LittleEndian, n) }

	for _, file := range [][]byte{{0x10, 0x11, 0x12}, {0x20, 0x21}, {0x30}, nil} {
		for _, seed := range file {
			word(16)

			for i := range 16 {
				b.WriteByte(seed + byte(i))
			}

			word(16)
		}

		word(0)
		marks = append(marks, int64(b.Len()))
	}

	path := filepath.Join(t.TempDir(), "scratch.tap")
	if err := os.WriteFile(path, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	return path, marks
}

// TestSetMagtape: SET MAGTAPE on a foreign tape, as VMS 7.1's was
// (docs/planning/PHASE-202 - image and incremental backup.md, subtask
// 20; testdata/mag202, which TestMAG202Oracle holds govax to whole):
// where each skip leaves the tape, /LOG's messages and $STATUS, the
// refusals, /END_OF_FILE's two tape marks, and /UNLOAD.
func TestSetMagtape(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	path, marks := magtapeReel(t)

	if _, err := s.Console.RTL.Mounts.Attach("MUA0", rms.AttachOptions{Name: path, Path: path, Tape: true,
		Kind: rms.AttachStanding}); err != nil {
		t.Fatal(err)
	}

	if got := s.Run("MOUNT/FOREIGN MUA0:"); !strings.Contains(got, "MOUNTED") {
		t.Fatalf("MOUNT/FOREIGN MUA0:\n%s", got)
	}

	unit := s.Console.RTL.Mounts.TapeUnit("MUA0")
	record := int64(24) // a 16-byte record and its two length words

	for _, c := range []struct {
		command, output, status string
		at                      int64
	}{
		{"/REWIND", "", "%X10000001", 0},
		{"/REWIND/LOG", "%SET-I-DEVSET1, MUA0: set to /REWIND\n", "%X107781FB", 0},
		{"/SKIP=FILES:1/LOG", "%SET-I-DEVSET2, MUA0: set to /SKIP_FILES = 1\n", "%X10778203", marks[0]},
		{"/SKIP=FILES:1", "", "%X10000001", marks[1]},
		// Back over files ends past the tape mark: -1 just after one
		// doesn't move, -2 is the file before (K02).
		{"/SKIP=FILES:-1", "", "%X10000001", marks[1]},
		{"/SKIP=FILES:-2/LOG", "%SET-I-DEVSET2, MUA0: set to /SKIP_FILES = -2\n", "%X10778203", marks[0]},
		{"/SKIP=FILES:-5", "", "%X10000001", 0},
		// Blocks and records are the same, and stop past a tape mark
		// (K03).
		{"/SKIP=BLOCK:2/LOG", "%SET-I-DEVSET2, MUA0: set to /SKIP_RECORDS = 2\n", "%X10778203", 2 * record},
		{"/SKIP=RECORD:-1", "", "%X10000001", record},
		{"/SKIP=RECORD:5", "%SET-E-NOTSET, error modifying MUA0:\n-SYSTEM-W-ENDOFFILE, end of file\n", "%X1077808A", marks[0]},
		// The logical end of the volume: FILES fails there, END_OF_TAPE
		// succeeds (K01, K04).
		{"/REWIND", "", "%X10000001", 0},
		{"/SKIP=FILES:10", "%SET-E-NOTSET, error modifying MUA0:\n-SYSTEM-W-ENDOFVOLUME, end of volume\n", "%X1077808A", marks[2]},
		{"/REWIND", "", "%X10000001", 0},
		{"/SKIP=END_OF_TAPE/LOG", "%SET-I-DEVSET1, MUA0: set to /END_OF_TAPE\n", "%X107781FB", marks[2]},
		{"/REWIND", "", "%X10000001", 0},
		// /SKIP before /REWIND; each reported in turn, $STATUS the
		// first's (K04).
		{"/SKIP=FILES:1/REWIND/LOG", "%SET-I-DEVSET2, MUA0: set to /SKIP_FILES = 1\n%SET-I-DEVSET1, MUA0: set to /REWIND\n", "%X10778203", 0},
		// A count is a word: 32,768 runs back, from BOT nowhere (K03).
		{"/SKIP=RECORD:32768", "", "%X10000001", 0},
		{"/RETENSION/REWIND/LOG", "%SET-I-NORETENSION, function not available on MUA0:; /RETENSION ignored\n%SET-I-DEVSET1, MUA0: set to /REWIND\n", "%X107783B3", 0},
		{"/DENSITY=6250/LOG", "%SET-I-DEVSET2, MUA0: set to /DENSITY = 6250\n", "%X10778203", 0},
		{"/DENSITY=DEFAULT", "%SET-E-INVQUAVAL, value 'DEFAULT' invalid for /DENSITY qualifier\n", "%X1077132A", 0},
		{"/SKIP=FILES:X", "%SET-E-INVQUAVAL, value 'X' invalid for /SKIP qualifier\n", "%X1077132A", 0},
		{"/RETENSION", "%DCL-W-CONFLICT, illegal combination of command elements - check documentation\n \\RETENSION\\\n", "%X00038258", 0},
		{"/SKIP=(FILES:1,BLOCK:1)", "%DCL-W-ONEVAL, list of values not allowed - check use of comma (,)\n \\1)\\\n", "%X00038158", 0},
		{"/LOG", "", "%X10000001", 0},
	} {
		got := s.Run("SET MAGTAPE MUA0:" + c.command)
		status := s.Run("SHOW SYMBOL $STATUS")

		if got != c.output || !strings.Contains(status, c.status) {
			t.Errorf("SET MAGTAPE MUA0:%s:\n%s%s, want\n%s  $STATUS == %q", c.command, got, status, c.output, c.status)
		}

		if at := unit.Position(); at != c.at {
			t.Errorf("SET MAGTAPE MUA0:%s: the tape at %d, want %d", c.command, at, c.at)
		}
	}

	// /END_OF_FILE between the two tape marks that end the volume: two
	// written there, the tape left between them (E01).
	s.Run("SET MAGTAPE MUA0:/REWIND")
	s.Run("SET MAGTAPE MUA0:/SKIP=FILES:3")

	if got := s.Run("SET MAGTAPE MUA0:/END_OF_FILE/LOG"); got != "%SET-I-EOFSET, end of file written on MUA0:\n" {
		t.Errorf("SET MAGTAPE MUA0:/END_OF_FILE/LOG:\n%s", got)
	}

	if at := unit.Position(); at != marks[3] {
		t.Errorf("after /END_OF_FILE, the tape at %d, want %d", at, marks[3])
	}

	if data, _ := os.ReadFile(path); !bytes.HasSuffix(data, make([]byte, 12)) || len(data) != int(marks[3])+4 {
		t.Errorf("after /END_OF_FILE, the reel is %d bytes ending % x, want %d ending in three tape marks", len(data), data[max(0, len(data)-12):], marks[3]+4)
	}

	// The refusals (X01, X02).
	for _, c := range []struct{ device, reason string }{
		{"SYS$SYSDEVICE:", "-CLI-E-IVDEVTYPE, invalid device type - specify a mailbox device"},
		{"MUA9:", "-SYSTEM-W-NOSUCHDEV, no such device available"},
		{"NOSUCH:", "-SYSTEM-W-NOSUCHDEV, no such device available"},
		{"MUA1:", "-SYSTEM-F-DEVNOTMOUNT, device is not mounted"},
	} {
		want := "%SET-E-NOTSET, error modifying " + c.device + "\n" + c.reason + "\n"
		if got := s.Run("SET MAGTAPE " + c.device + "/REWIND"); got != want {
			t.Errorf("SET MAGTAPE %s/REWIND:\n%s, want\n%s", c.device, got, want)
		}
	}

	// /UNLOAD takes the reel out; the tape stays mounted, and a function
	// then is VOLINV (U01).
	if got := s.Run("SET MAGTAPE MUA0:/UNLOAD/LOG"); got != "%SET-I-DEVSET1, MUA0: set to /UNLOAD\n" {
		t.Errorf("SET MAGTAPE MUA0:/UNLOAD/LOG:\n%s", got)
	}

	if got := tapeDVI(s, "MUA0:", "MNT"); got != "TRUE" {
		t.Errorf("after /UNLOAD, MNT is %s, want TRUE", got)
	}

	if got := s.Run("SET MAGTAPE MUA0:/REWIND"); got != "%SET-E-NOTSET, error modifying MUA0:\n-SYSTEM-F-VOLINV, volume is not software enabled\n" {
		t.Errorf("SET MAGTAPE MUA0:/REWIND after /UNLOAD:\n%s", got)
	}

	// DISMOUNT then ends the mount without a message (U01).
	if got := s.Run("DISMOUNT MUA0:"); got != "" {
		t.Errorf("DISMOUNT MUA0: after /UNLOAD:\n%s", got)
	}

	if got := tapeDVI(s, "MUA0:", "MNT"); got != "FALSE" {
		t.Errorf("after DISMOUNT, MNT is %s, want FALSE", got)
	}
}

// TestSetMagtapeLabeled: SET MAGTAPE refuses a tape mounted with labels,
// DEVNOTFOR (testdata/mag202's X02).
func TestSetMagtapeLabeled(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	loadReel(t, s, "MUA1", false)

	s.Run("INITIALIZE MUA1: LBL202")

	if got := s.Run("MOUNT MUA1: LBL202"); !strings.Contains(got, "MOUNTED") {
		t.Fatalf("MOUNT MUA1: LBL202:\n%s", got)
	}

	want := "%SET-E-NOTSET, error modifying MUA1:\n-CLI-E-DEVNOTFOR, device not mounted foreign\n"
	if got := s.Run("SET MAGTAPE MUA1:/SKIP=FILES:1/LOG"); got != want {
		t.Errorf("SET MAGTAPE MUA1:/SKIP=FILES:1/LOG:\n%s, want\n%s", got, want)
	}
}
