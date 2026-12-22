package dclcmd_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/backup"
	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/rms"
)

// physReel puts a copy of VMS 7.1's reel PHYS01, which holds PHYS.BCK,
// the physical save of the probe's volume (testdata/inc202's P01), in
// drive.
func physReel(t *testing.T, s *consoletest.System, drive string) {
	t.Helper()

	path := inc202Disk(t, "phys.tap")
	if _, err := s.Console.RTL.Mounts.Attach(drive, rms.AttachOptions{Name: path, Path: path, Tape: true, Kind: rms.AttachStanding}); err != nil {
		t.Fatal(err)
	}
}

// vmsPhysicalSet is VMS's PHYS.BCK, read from its reel.
func vmsPhysicalSet(t *testing.T) *backup.SaveSet {
	t.Helper()

	reel, err := os.ReadFile(filepath.Join(inc202, "vax", "phys.tap"))
	if err != nil {
		t.Fatal(err)
	}

	// The reel's 8192-byte records, between its labels' 80-byte ones.
	var blocks []byte

	for at := 0; at+4 <= len(reel); {
		n := int(uint32(reel[at]) | uint32(reel[at+1])<<8 | uint32(reel[at+2])<<16)
		at += 4

		if n == 0 || reel[at-1] == 0xFF {
			continue
		}

		if n == 8192 {
			blocks = append(blocks, reel[at:at+n]...)
		}

		at += n + n&1 + 4
	}

	set, err := backup.Read(bytes.NewReader(blocks), int64(len(blocks)), backup.Options{})
	if err != nil {
		t.Fatal(err)
	}

	return set
}

// physicalStatus checks the last command's $STATUS.
func physicalStatus(t *testing.T, s *consoletest.System, command, want string) {
	t.Helper()

	if got := strings.TrimSpace(s.Run(`SHOW SYMBOL $STATUS`)); got != `$STATUS == "`+want+`"` {
		t.Errorf("%s: $STATUS %s, want %s", command, got, want)
	}
}

// withoutReelMount is a command's output without govax's MOUNTED for the
// reel BACKUP mounts, which VMS's had mounted from the save before.
func withoutReelMount(out string) string {
	return strings.Replace(out, "%MOUNT-I-MOUNTED, PHYS01 mounted on _GOVAX$MUA1:\n", "", 1)
}

// TestBackupPhysicalList lists VMS 7.1's physical save set as VMS listed
// it, briefly and in full alike: the summary, then "Physical save of
// volume" with the device, its type, the label, and its blocks
// (testdata/inc202's P01).
func TestBackupPhysicalList(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	physReel(t, s, "MUA1")

	for _, command := range []string{
		"BACKUP/LIST/NOASSIST MUA1:PHYS.BCK/REWIND",
		"BACKUP/LIST/FULL/NOASSIST MUA1:PHYS.BCK/REWIND",
	} {
		got := strings.ReplaceAll(withoutReelMount(s.Run(command)), "\r", "")
		if want := inc202Output(t, "P01", command); got != want {
			t.Errorf("%s:\n%s\nVMS's:\n%s", command, got, want)
		}
	}
}

// TestBackupPhysicalRestore restores VMS's physical save set to the
// target mounted foreign, as P01 did: CREATED, the disk's every block the
// save set's, and its foreign mount named for the volume now on it; a
// compare says nothing; a restore without /PHYSICAL is PHYSET.
func TestBackupPhysicalRestore(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	physReel(t, s, "MUA1")

	target := inc202Disk(t, "target.dsk")
	attachDisk(t, s, "DUA3", target)
	s.Run(`MOUNT/FOREIGN DUA3:`)

	for _, command := range []string{
		"BACKUP/PHYSICAL/LOG/NOASSIST MUA1:PHYS.BCK/REWIND DUA3:",
		"BACKUP/PHYSICAL/COMPARE/NOASSIST MUA1:PHYS.BCK/REWIND DUA3:",
	} {
		if got, want := withoutReelMount(s.Run(command)), inc202Output(t, "P01", command); got != want {
			t.Errorf("%s:\n%s\nVMS's:\n%s", command, got, want)
		}

		physicalStatus(t, s, command, "%X10000001")
	}

	disk, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}

	set := vmsPhysicalSet(t)
	for _, run := range set.LBNs {
		at := int(run.LBN) * backup.LBNSize
		if !bytes.Equal(disk[at:at+len(run.Data)], run.Data) {
			t.Errorf("the disk's blocks from %d aren't the save set's", run.LBN)

			break
		}
	}

	if got := s.Run(`SHOW DEVICE DUA3:`); !strings.Contains(got, "INC202") {
		t.Errorf("the restored disk:\n%s", got)
	}

	command := "BACKUP/NOASSIST MUA1:PHYS.BCK/REWIND [.P01]"
	if got, want := s.Run(command), inc202Output(t, "P01", command); got != want {
		t.Errorf("%s: %q, VMS's %q", command, got, want)
	}

	physicalStatus(t, s, command, "%X10A38144")

	// The volume restored mounts as VMS's.
	s.Quietly(`DISMOUNT/NOUNLOAD DUA3:`)

	if got := s.Run(`MOUNT DUA3: INC202`); !strings.Contains(got, "INC202 mounted") {
		t.Errorf("MOUNT of the restored volume:\n%s", got)
	}
}

// TestBackupPhysicalSave saves the probe's volume mounted Files-11, as
// P01 saved it: COPIED for the disk, and a physical save set whose
// volume record is VMS's, byte for byte (the same RX33 and label), its
// first block packed as VMS's, and its blocks the disk's.
func TestBackupPhysicalSave(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	source := sourceVolume(t, s)

	out := filepath.Join(t.TempDir(), "phys.bck")
	command := `BACKUP/PHYSICAL/LOG DUA2: "` + out + `"/SAVE_SET/BLOCK_SIZE=8192`

	if got := s.Run(command); got != "%BACKUP-S-COPIED, copied DUA2:\n" {
		t.Errorf("the save: %q", got)
	}

	physicalStatus(t, s, command, "%X10000001")

	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}

	set, err := backup.Read(bytes.NewReader(data), int64(len(data)), backup.Options{})
	if err != nil {
		t.Fatal(err)
	}

	vms := vmsPhysicalSet(t)

	if set.Physical == nil {
		t.Fatal("no physical volume record")
	}

	if got, want := backup.EncodePhysicalVolume(*set.Physical), backup.EncodePhysicalVolume(*vms.Physical); !bytes.Equal(got, want) {
		t.Errorf("the volume record:\n% x\nVMS's:\n% x", got, want)
	}

	if set.PhysicalBlocks() != 2400 || len(set.Files) != 0 {
		t.Errorf("%d blocks, %d files", set.PhysicalBlocks(), len(set.Files))
	}

	first, err := backup.Records(data[:8192])
	if err != nil {
		t.Fatal(err)
	}

	if len(first) != 3 || first[1].Type != backup.RecordPhysVolume || first[2].Type != backup.RecordLBN || len(first[2].Body) != 14*backup.LBNSize {
		t.Errorf("the first block's records: %+v", first)
	}

	disk, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}

	var saved []byte
	for _, run := range set.LBNs {
		saved = append(saved, run.Data...)
	}

	if !bytes.Equal(saved, disk[:len(saved)]) {
		t.Error("the save set's blocks aren't the disk's")
	}

	list := s.Run(`BACKUP/LIST "` + out + `"/SAVE_SET`)
	if !strings.Contains(list, "\nPhysical save of volume\nDevice:            :\nDevice type:       RX33\nLabel:             INC202      \nTotal blocks:      2400\n\n\nEnd of save set") {
		t.Errorf("the listing:\n%s", list)
	}
}

// TestBackupPhysicalCopy copies the probe's volume to the target mounted
// foreign, block for block: CREATED for the target (unconfirmed), a
// compare of the two disks silent, and after a change to the source,
// VERIFYERR for each block that differs.
func TestBackupPhysicalCopy(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	source := sourceVolume(t, s)

	target := inc202Disk(t, "target.dsk")
	attachDisk(t, s, "DUA3", target)
	s.Run(`MOUNT/FOREIGN DUA3:`)

	command := `BACKUP/PHYSICAL/LOG/VERIFY DUA2: DUA3:`
	if got, want := s.Run(command), "%BACKUP-S-CREATED, created DUA3:\n%BACKUP-I-STARTVERIFY, starting verification pass\n"; got != want {
		t.Errorf("%s: %q, want %q", command, got, want)
	}

	a, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}

	b, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(a[:2400*backup.LBNSize], b[:2400*backup.LBNSize]) {
		t.Error("the copy's blocks aren't the source's")
	}

	if got := s.Run(`BACKUP/PHYSICAL/COMPARE DUA2: DUA3:`); got != "" {
		t.Errorf("the compare: %q", got)
	}

	s.Quietly(`OPEN/WRITE OUT DUA2:[A]CHANGED.TXT`, `WRITE OUT "a change"`, `CLOSE OUT`)

	got := s.Run(`BACKUP/PHYSICAL/COMPARE DUA2: DUA3:`)
	if !strings.HasPrefix(got, "%BACKUP-E-VERIFYERR, verification error for block ") || !strings.HasSuffix(got, " of DUA3:\n") {
		t.Errorf("the compare after a change:\n%s", got)
	}

	physicalStatus(t, s, "the compare after a change", "%X10A38272")
}

// TestBackupPhysicalRefusals: VMS's refusals in P01 (INCONQUALS for
// /RECORD and /IMAGE, PHYFILSPE for a file specification, NONPHYSET for
// a save set that isn't a physical save's), and govax's (unconfirmed):
// the other contradictory qualifiers, an output mounted Files-11, one
// drive both input and output, an output of another size, and an input
// mounted Files-11 without LOG_IO or PHY_IO.
func TestBackupPhysicalRefusals(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	sourceVolume(t, s)

	full := fullSaveSet(t)

	for _, c := range []struct{ command, ran, status string }{
		{"BACKUP/PHYSICAL/RECORD DUA2: X.BCK/SAVE_SET", "", "%X10A380E4"},
		{"BACKUP/PHYSICAL DUA2:[A]*.* X.BCK/SAVE_SET", "", "%X10A380BC"},
		{"BACKUP/PHYSICAL/IMAGE DUA2: X.BCK/SAVE_SET", "", "%X10A380E4"},
		{"BACKUP/PHYSICAL FULL.BCK/SAVE_SET DUA3:", `BACKUP/PHYSICAL "` + full + `"/SAVE_SET DUA3:`, "%X10A3814C"},
	} {
		ran := c.ran
		if ran == "" {
			ran = c.command
		}

		if c.status == "%X10A3814C" {
			attachDisk(t, s, "DUA3", inc202Disk(t, "target.dsk"))
			s.Run(`MOUNT/FOREIGN DUA3:`)
		}

		if got, want := s.Run(ran), inc202Output(t, "P01", c.command); got != want {
			t.Errorf("%s: %q, VMS's %q", c.command, got, want)
		}

		physicalStatus(t, s, c.command, c.status)
	}

	for _, c := range []struct{ command, want string }{
		{"BACKUP/PHYSICAL/DELETE DUA2: X.BCK/SAVE_SET", "%BACKUP-F-INCONQUALS, qualifier /DELETE contradicts qualifier /PHYSICAL\n"},
		{"BACKUP/PHYSICAL/JOURNAL DUA2: X.BCK/SAVE_SET", "%BACKUP-F-INCONQUALS, qualifier /JOURNAL contradicts qualifier /PHYSICAL\n"},
		{"BACKUP/PHYSICAL DUA3: DUA2:", "%BACKUP-F-MOUNTFOR, DUA2: must be mounted /FOREIGN\n"},
		{"BACKUP/PHYSICAL DUA3: DUA3:", "%BACKUP-F-PHYSAMEDEV, input and output are both DUA3:\n"},
	} {
		if got := s.Run(c.command); got != c.want {
			t.Errorf("%s: %q, want %q", c.command, got, c.want)
		}
	}

	// A restore to a disk of another size, an RX50's 800 blocks.
	small := filepath.Join(t.TempDir(), "rx50.dsk")
	if err := os.WriteFile(small, make([]byte, 800*backup.LBNSize), 0o600); err != nil {
		t.Fatal(err)
	}

	attachDisk(t, s, "DUA4", small)
	s.Run(`MOUNT/FOREIGN DUA4:`)
	physReel(t, s, "MUA1")

	if got, want := s.Run(`BACKUP/PHYSICAL/NOASSIST MUA1:PHYS.BCK/REWIND DUA4:`), "%BACKUP-F-PHYSIZE, DUA4: has 800 blocks, not the 2400 of the disk saved\n"; withoutReelMount(got) != want {
		t.Errorf("a restore to another size: %q, want %q", got, want)
	}

	// Without LOG_IO or PHY_IO, a volume mounted Files-11 can't be read.
	s.Quietly(`SET PROCESS/PRIVILEGES=NOALL`)

	if got, want := s.Run(`BACKUP/PHYSICAL DUA2: X.BCK/SAVE_SET`), "%BACKUP-F-OPENIN, error opening DUA2: as input\n-SYSTEM-F-NOPRIV, insufficient privilege or object protection violation\n"; got != want {
		t.Errorf("without the privilege: %q, want %q", got, want)
	}
}
