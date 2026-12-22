package dclcmd_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/rms"
)

// fullReel puts a copy of VMS 7.1's reel, which holds FULL.BCK, INC1.BCK,
// and INC2.BCK, in drive.
func fullReel(t *testing.T, s *consoletest.System, drive string) {
	t.Helper()

	data, err := os.ReadFile(filepath.Join(inc202, "vax", "full.tap"))
	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(t.TempDir(), "full.tap")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := s.Console.RTL.Mounts.Attach(drive, rms.AttachOptions{Name: path, Path: path, Tape: true, Kind: rms.AttachStanding}); err != nil {
		t.Fatal(err)
	}
}

// dateLine is a DIRECTORY/DATE=(MODIFIED,BACKUP) line.
var dateLine = regexp.MustCompile(`(?m)^([A-Z0-9$_]+\.[A-Z0-9$_]*;\d+)\s+(\d+-[A-Z]+-\d+ [0-9:.]+)\s+(\d+-[A-Z]+-\d+ [0-9:.]+)`)

// volumeDates are each file's revision and backup dates in a
// DIRECTORY/DATE=(MODIFIED,BACKUP) of every directory, by directory and
// name.
func volumeDates(out string) map[string]string {
	dates := map[string]string{}
	dir := ""

	for _, block := range strings.Split(out, "\nDirectory ") {
		if d, _, ok := strings.Cut(block, "\n"); ok {
			dir = strings.TrimSpace(d)
		}

		for _, m := range dateLine.FindAllStringSubmatch(block, -1) {
			dates[dir+m[1]] = m[2] + " " + m[3]
		}
	}

	return dates
}

// compareDates holds the restored volume's revision and backup dates to
// VMS's in case id.
func compareDates(t *testing.T, s *consoletest.System, id string) {
	t.Helper()

	want := volumeDates(inc202Output(t, id, "@INC202V DUA3:"))
	got := volumeDates(s.Run(`DIRECTORY/DATE=(MODIFIED,BACKUP) DUA3:[000000...]*.*;*`))

	if len(want) < 20 {
		t.Fatalf("VMS's listing has %d files", len(want))
	}

	for name, dates := range want {
		if got[name] != dates {
			t.Errorf("%s: dates %q, VMS's %q", name, got[name], dates)
		}
	}
}

// incrementalOutput is VMS's output of an incremental restore in case
// id, after the reel's MOUNTED.
func incrementalOutput(t *testing.T, id, set string) string {
	t.Helper()

	out := inc202Output(t, id, "BACKUP/INCREMENTAL/LOG/NOASSIST MUA1:"+set+" DUA3:")
	if _, rest, ok := strings.Cut(out, "%MOUNT-I-MOUNTED, FULL01 mounted on _SIMVAX$MUA1:\n"); ok {
		out = rest
	}

	return out
}

// restoreIncremental restores set from the reel in MUA1: onto DUA3: and
// holds its output to VMS's in case id.
func restoreIncremental(t *testing.T, s *consoletest.System, id, set string) {
	t.Helper()

	got := s.Run(`BACKUP/INCREMENTAL/LOG MUA1:` + set + `/REWIND DUA3:`)
	if _, rest, ok := strings.Cut(got, "%MOUNT-I-MOUNTED, FULL01 mounted on _GOVAX$MUA1:\n"); ok {
		got = rest
	}

	if want := incrementalOutput(t, id, set); got != want {
		t.Errorf("%s's restore:\n%s\nVMS's:\n%s", set, got, want)
	}

	if got := strings.TrimSpace(s.Run(`SHOW SYMBOL $STATUS`)); got != `$STATUS == "%X10000001"` {
		t.Errorf("%s's $STATUS: %s", set, got)
	}
}

// TestBackupIncrementalOldestFirst: the incrementals restored oldest
// first over an image restore with /NOINITIALIZE (testdata/inc202's
// R03): INC1.BCK deletes what round 1 deleted and renamed away, makes
// [C], and makes and replaces what changed; INC2.BCK deletes [C] and
// what's in it, under the MFD's path, and what else round 2 deleted. The
// volume after both has every file at VMS's file ID, with VMS's sizes,
// owner, protection, and dates.
func TestBackupIncrementalOldestFirst(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	attachDisk(t, s, "DUA3", inc202Disk(t, "target.dsk"))
	fullReel(t, s, "MUA1")

	s.Quietly(`INITIALIZE/CLUSTER_SIZE=3/MAXIMUM_FILES=100 DUA3: OTHER`)
	s.Run(`MOUNT/FOREIGN DUA3:`)
	s.Run(`BACKUP/IMAGE/NOINITIALIZE "` + fullSaveSet(t) + `"/SAVE_SET DUA3:`)
	s.Quietly(`DISMOUNT DUA3:`)
	s.Run(`MOUNT/OVERRIDE=IDENTIFICATION DUA3:`)

	restoreIncremental(t, s, "R03", "INC1.BCK")
	restoreIncremental(t, s, "R03", "INC2.BCK")

	compareVolume(t, s, "R03", map[string]bool{"DUA3:[000000]BADBLK.SYS;1": true})
	compareDates(t, s, "R03")
}

// TestBackupIncrementalNewestFirst: the incrementals restored newest
// first, the manual's way, over an image restore (testdata/inc202's
// R02). INC1.BCK after INC2.BCK deletes nothing, doesn't make [C], which
// round 2 deleted, and leaves NEW.TXT, which INC2.BCK's is newer than;
// it makes what INC2.BCK didn't have. The volume is as R03's, but for
// the file IDs the other order gave, as VMS's. A third restore of
// INC1.BCK, without /LOG, says nothing (R04).
func TestBackupIncrementalNewestFirst(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	attachDisk(t, s, "DUA3", inc202Disk(t, "target.dsk"))
	fullReel(t, s, "MUA1")

	s.Run(`MOUNT/FOREIGN DUA3:`)
	s.Run(`BACKUP/IMAGE "` + fullSaveSet(t) + `"/SAVE_SET DUA3:`)
	s.Quietly(`DISMOUNT DUA3:`)
	s.Run(`MOUNT/OVERRIDE=IDENTIFICATION DUA3:`)

	restoreIncremental(t, s, "R02", "INC2.BCK")
	restoreIncremental(t, s, "R02", "INC1.BCK")

	compareVolume(t, s, "R02", map[string]bool{"DUA3:[000000]BADBLK.SYS;1": true})
	compareDates(t, s, "R02")

	typed := s.Run(`TYPE DUA3:[A]NEW.TXT,DUA3:[B]CHG.TXT,DUA3:[B]REN.TXT,DUA3:[A.SUB]S2.TXT`)
	if want := inc202Output(t, "R02", "TYPE DUA3:[A]NEW.TXT,DUA3:[B]CHG.TXT,DUA3:[B]REN.TXT,DUA3:[A.SUB]S2.TXT"); typed != want {
		t.Errorf("the files typed:\n%s\nVMS's:\n%s", typed, want)
	}

	if got := s.Run(`BACKUP/INCREMENTAL MUA1:INC1.BCK/REWIND DUA3:`); strings.Contains(got, "%BACKUP") {
		t.Errorf("the third restore of INC1.BCK:\n%s", got)
	}
}

// TestBackupIncrementalRefusals: /INCREMENTAL's output is a device and
// nothing more, and its input a save set, or the command ends with
// INCFILSPE; with /IMAGE it is INCONQUALS (testdata/inc202's R04 and
// E01). Without write access to the volume's INDEXF.SYS it is OPENOUT
// over NOPRIV, and onto a disk mounted foreign MOUNTF11 (both
// unconfirmed).
func TestBackupIncrementalRefusals(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	attachDisk(t, s, "DUA3", inc202Disk(t, "target.dsk"))
	fullReel(t, s, "MUA1")

	set := fullSaveSet(t)

	for _, c := range []struct{ command, want, status string }{
		{`BACKUP/INCREMENTAL MUA1:INC1.BCK DUA3:[A]`, "%BACKUP-F-INCFILSPE, /INCREMENTAL specification must have only device name\n", "%X10A380CC"},
		{`BACKUP/INCREMENTAL SYS$LOGIN:*.* DUA3:`, "%BACKUP-F-INCFILSPE, /INCREMENTAL specification must have only device name\n", "%X10A380CC"},
		{`BACKUP/INCREMENTAL SYS$LOGIN:*.* X.BCK/SAVE_SET`, "%BACKUP-F-INCFILSPE, /INCREMENTAL specification must have only device name\n", "%X10A380CC"},
		{`BACKUP/IMAGE/INCREMENTAL "` + set + `"/SAVE_SET DUA3:`, "%BACKUP-F-INCONQUALS, qualifier /INCREMENTAL contradicts qualifier /IMAGE\n", "%X10A380E4"},
	} {
		if got := s.Run(c.command); got != c.want {
			t.Errorf("%s: %q, want %q", c.command, got, c.want)
		}

		if got := strings.TrimSpace(s.Run(`SHOW SYMBOL $STATUS`)); got != `$STATUS == "`+c.status+`"` {
			t.Errorf("%s: $STATUS %s", c.command, got)
		}
	}

	// Without write access to INDEXF.SYS (govax's message).
	s.Run(`MOUNT/OVERRIDE=IDENTIFICATION DUA3:`)
	s.Quietly("SET UIC [300,1]", "SET PROCESS/PRIVILEGES=NOALL")

	want := "%BACKUP-E-OPENOUT, error opening DUA3:[000000]INDEXF.SYS;1 as output\n-SYSTEM-F-NOPRIV, insufficient privilege or object protection violation\n"
	if got := s.Run(`BACKUP/INCREMENTAL MUA1:INC1.BCK/REWIND DUA3:`); got != want {
		t.Errorf("without write access to INDEXF.SYS:\n%s", got)
	}

	s.Quietly("SET PROCESS/PRIVILEGES=ALL", "SET UIC [1,4]", "DISMOUNT DUA3:")
	s.Run(`MOUNT/FOREIGN DUA3:`)

	if got, want := s.Run(`BACKUP/INCREMENTAL MUA1:INC1.BCK DUA3:`), "%BACKUP-F-MOUNTF11, DUA3: must be mounted Files-11\n"; got != want {
		t.Errorf("onto a disk mounted foreign: %q, want %q", got, want)
	}
}
