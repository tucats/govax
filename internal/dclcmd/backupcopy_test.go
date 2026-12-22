package dclcmd_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// TestBackupImageCopy: an image copy of the probe's volume to a disk
// mounted foreign (testdata/inc202's C01): NOBACKUP first, then CREATED
// for each file but the reserved files copied as headers only, as
// VMS's; an image compare with the disk still foreign is MOUNTF11; and
// the volume, mounted Files-11, is VMS's file for file, and compares
// with the source silently.
func TestBackupImageCopy(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	sourceVolume(t, s)
	attachDisk(t, s, "DUA3", inc202Disk(t, "target.dsk"))
	s.Run(`MOUNT/FOREIGN DUA3:`)

	got := s.Run(`BACKUP/IMAGE/LOG DUA2: DUA3:`)
	if want := inc202Output(t, "C01", "BACKUP/IMAGE/LOG DUA2: DUA3:"); got != want {
		t.Errorf("the copy:\n%s\nVMS's:\n%s", got, want)
	}

	if got := strings.TrimSpace(s.Run(`SHOW SYMBOL $STATUS`)); got != `$STATUS == "%X10000001"` {
		t.Errorf("the copy's $STATUS: %s", got)
	}

	got = s.Run(`BACKUP/IMAGE/COMPARE DUA2: DUA3:`)
	if want := inc202Output(t, "C01", "BACKUP/IMAGE/COMPARE DUA2: DUA3:"); got != want {
		t.Errorf("the compare with the disk foreign: %q, VMS's %q", got, want)
	}

	if got := strings.TrimSpace(s.Run(`SHOW SYMBOL $STATUS`)); got != `$STATUS == "%X10A380D4"` {
		t.Errorf("MOUNTF11's $STATUS: %s", got)
	}

	s.Quietly(`DISMOUNT DUA3:`)
	s.Run(`MOUNT/OVERRIDE=IDENTIFICATION DUA3:`)
	compareVolume(t, s, "C01", map[string]bool{"DUA3:[000000]BADBLK.SYS;1": true})

	if got := s.Run(`BACKUP/IMAGE/COMPARE DUA2: DUA3:`); got != "" {
		t.Errorf("the compare with the copy mounted:\n%s", got)
	}

	// A copy's output mounted Files-11 is MOUNTFOR (unconfirmed).
	if got, want := s.Run(`BACKUP/IMAGE DUA2: DUA3:`), "%BACKUP-F-MOUNTFOR, DUA3: must be mounted /FOREIGN\n"; got != want {
		t.Errorf("a copy onto a Files-11 volume: %q, want %q", got, want)
	}
}

// TestBackupFileCopy: files copied to a directory, with /LOG (CREDIR,
// then CREATED for each); compared with the files, COMPARED for each,
// naming the copy; a copy changed and compared again, VERIFYERR; a copy
// with /RECORD, NOBACKUP before the rest and STARTRECORD after, the
// source's backup dates set; and a copy with /DELETE, which deletes the
// files copied (testdata/inc202's C02). VMS's default directory was
// DUA1:[INC202], here DUA0:[INC202].
func TestBackupFileCopy(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	sourceVolume(t, s)
	s.Quietly(`CREATE/DIRECTORY DUA0:[INC202]`, `SET DEFAULT DUA0:[INC202]`)

	vms := func(command string) string {
		return strings.ReplaceAll(inc202Output(t, "C02", command), "DUA1:", "DUA0:")
	}

	for _, command := range []string{
		`BACKUP/LOG DUA2:[A]*.TXT;* [.C02]`,
		`BACKUP/COMPARE/LOG DUA2:[A]*.TXT;* [.C02]*.*;*`,
	} {
		if got, want := s.Run(command), vms(command); got != want {
			t.Errorf("%s:\n%s\nVMS's:\n%s", command, got, want)
		}

		if got := strings.TrimSpace(s.Run(`SHOW SYMBOL $STATUS`)); got != `$STATUS == "%X10000001"` {
			t.Errorf("%s: $STATUS %s", command, got)
		}
	}

	s.Quietly(`OPEN/APPEND OUT [.C02]A1.TXT`, `WRITE OUT "a line more"`, `CLOSE OUT`)

	command := `BACKUP/COMPARE DUA2:[A]A1.TXT [.C02]A1.TXT`
	if got, want := s.Run(command), vms(command); got != want {
		t.Errorf("%s:\n%s\nVMS's:\n%s", command, got, want)
	}

	if got := strings.TrimSpace(s.Run(`SHOW SYMBOL $STATUS`)); got != `$STATUS == "%X10A38272"` {
		t.Errorf("VERIFYERR's $STATUS: %s", got)
	}

	command = `BACKUP/RECORD/LOG DUA2:[B]*.TXT;* [.C02R]`

	got := s.Run(command)
	if want := vms(command); got != want {
		t.Errorf("%s:\n%s\nVMS's:\n%s", command, got, want)
	}

	if dates := s.Run(`DIRECTORY/DATE=BACKUP DUA2:[B]*.TXT;*`); strings.Contains(dates, "<None specified>") || strings.Count(dates, "-20") != 4 {
		t.Errorf("the backup dates recorded:\n%s", dates)
	}

	command = `BACKUP/DELETE/LOG [.C02]NEW.TXT;* [.C02D]`
	if got, want := s.Run(command), vms(command); got != want {
		t.Errorf("%s:\n%s\nVMS's:\n%s", command, got, want)
	}

	listing := s.Run(`DIRECTORY [.C02],[.C02D]`)
	if want := vms(`DIRECTORY [.C02],[.C02D]`); listing != want {
		t.Errorf("the directories after:\n%s\nVMS's:\n%s", listing, want)
	}
}
