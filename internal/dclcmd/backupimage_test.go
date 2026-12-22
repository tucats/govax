package dclcmd_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/backup"
	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/termscript"
)

// inc202 is the probe testdata/inc202's directory.
var inc202 = filepath.Join("..", "..", "testdata", "inc202")

// inc202Output is what VMS 7.1 wrote after the command in case id of
// inc202's capture, without the command's echo, the carriage returns and
// NULs, and the prompt after it.
func inc202Output(t *testing.T, id, command string) string {
	t.Helper()

	r, err := termscript.ReadRecord(filepath.Join(inc202, "vax", "inc202.capture"))
	if err != nil {
		t.Fatal(err)
	}

	c := r.Case(id)
	if c == nil {
		t.Fatalf("no case %s in inc202's capture", id)
	}

	for _, p := range c.Pieces {
		if p.Sent != `TYPE "`+command+`"` {
			continue
		}

		out := string(p.Output)
		if _, rest, ok := strings.Cut(out, "\r\n"); ok {
			out = rest
		}

		out = strings.NewReplacer("\r", "", "\x00", "").Replace(out)

		return strings.TrimSuffix(out, "$ ")
	}

	t.Fatalf("no %q in case %s of inc202's capture", command, id)

	return ""
}

// TestBackupListImage lists VMS 7.1's image save sets as VMS listed
// them (testdata/inc202's I02 and I01): the save set summary, the
// volume summary, and the files.
func TestBackupListImage(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	saveSet := filepath.Join(inc202, "vax", "full.bck")

	got := strings.ReplaceAll(s.Run(`BACKUP/LIST "`+saveSet+`"/SAVE_SET`), "\r", "")
	if want := inc202Output(t, "I02", "BACKUP/LIST FULL.BCK/SAVE_SET"); got != want {
		t.Errorf("FULL.BCK listed as\n%s\nVMS listed it\n%s", got, want)
	}

	// The reel's copy, listed in full: its image section, as VMS's
	// listing of the reel showed it.
	full := strings.ReplaceAll(s.Run(`BACKUP/LIST/FULL "`+saveSet+`"/SAVE_SET`), "\r", "")
	vms := inc202Output(t, "I01", "BACKUP/LIST/FULL/NOASSIST MUA1:FULL.BCK/REWIND")

	section := func(listing string) string {
		start := strings.Index(listing, "Image save of volume set")
		end := strings.Index(listing, "[000000]000000.DIR;1")

		if start < 0 || end < start {
			return ""
		}

		return listing[start:end]
	}

	if got, want := section(full), section(vms); got == "" || got != want {
		t.Errorf("the image section\n%s\nVMS's\n%s", got, want)
	}
}

// sourceVolume mounts a copy of VMS 7.1's volume testdata/inc202's
// source.dsk on DUA2, as the probe left it: the volume of its image
// saves, with the changes of its incremental rounds.
func sourceVolume(t *testing.T, s *consoletest.System) string {
	t.Helper()

	path := inc202Disk(t, "source.dsk")

	if got := s.Run(`MOUNT/CONTAINER="` + path + `" DUA2: INC202`); !strings.Contains(got, "MOUNTED") {
		t.Fatalf("MOUNT:\n%s", got)
	}

	return path
}

// inc202Disk copies the probe's container name (source.dsk, VMS's
// volume, or target.dsk) to a temporary file, and gives its path.
func inc202Disk(t *testing.T, name string) string {
	t.Helper()

	data, err := os.ReadFile(filepath.Join(inc202, "vax", name))
	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}

	return path
}

// savedRecords is a save set's records by file: its file record's flags,
// its attributes' types and sizes, and its data records' flags.
type savedRecords struct {
	flags     backup.RecordFlag
	layout    string
	dataFlags []backup.RecordFlag
}

// recordsByFile reads data, a save set, into its files' records, and
// its first data block's records.
func recordsByFile(t *testing.T, data []byte) (map[string]*savedRecords, []backup.Record) {
	t.Helper()

	set, err := backup.Read(bytes.NewReader(data), int64(len(data)), backup.Options{})
	if err != nil {
		t.Fatal(err)
	}

	size := int(set.Summary.BlockSize)
	files := map[string]*savedRecords{}

	var (
		current *savedRecords
		first   []backup.Record
		n       int
	)

	for at := 0; at+size <= len(data); at += size {
		block := data[at : at+size]
		if backup.ParseHeader(block).Application != backup.ApplicationData {
			continue
		}

		records, err := backup.Records(block)
		if err != nil {
			t.Fatal(err)
		}

		if first == nil {
			first = records
		}

		for _, r := range records {
			switch r.Type {
			case backup.RecordFile:
				a := set.Files[n].Attributes
				n++

				var layout strings.Builder
				for _, at := range a.List {
					fmt.Fprintf(&layout, "%d(%d) ", at.Type, len(at.Value))
				}

				current = &savedRecords{flags: r.Flags, layout: layout.String()}
				files[a.Name] = current
			case backup.RecordVBN:
				current.dataFlags = append(current.dataFlags, r.Flags)
			}
		}
	}

	return files, first
}

// TestBackupImageSave saves VMS 7.1's volume with BACKUP/IMAGE as VMS
// saved it (testdata/inc202's E01, the same volume and command): the
// files in its order, the reserved files' headers alone; the volume
// summary as VMS's FULL.BCK has it, byte for byte; the file ID record
// the volume's headers' sequence numbers; and each file's records laid
// out as VMS laid out the same file's in FULL.BCK.
func TestBackupImageSave(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	sourceVolume(t, s)

	const command = "BACKUP/IMAGE/FAST/LOG DUA2: FASTIMG.BCK/SAVE_SET"

	out := filepath.Join(t.TempDir(), "fastimg.bck")
	ran := strings.Replace(command, "FASTIMG.BCK", `"`+out+`"`, 1)

	if got, want := strings.ReplaceAll(s.Run(ran), "\r", ""), inc202Output(t, "E01", command); got != want {
		t.Errorf("%s:\n%s\nVMS:\n%s", command, got, want)
	}

	ours, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}

	vms, err := os.ReadFile(filepath.Join(inc202, "vax", "full.bck"))
	if err != nil {
		t.Fatal(err)
	}

	got, gotFirst := recordsByFile(t, ours)
	want, wantFirst := recordsByFile(t, vms)

	// Block 1: the summary, the volume summary (the same volume, the
	// same bytes), the file IDs, then the files.
	if len(gotFirst) < 4 || gotFirst[1].Type != backup.RecordVolume || gotFirst[2].Type != backup.RecordFileID {
		t.Fatalf("the first block's records: %+v", gotFirst)
	}

	if !bytes.Equal(gotFirst[1].Body, wantFirst[1].Body) {
		t.Errorf("the volume summary:\n% x\nVMS's:\n% x", gotFirst[1].Body, wantFirst[1].Body)
	}

	// The volume's headers: the reserved files' (n,n), S2.TXT's (15,3)
	// and the other files' sequence 1, the two deleted files' (21 and
	// 27) as their headers keep them, and 0 for the slots never used.
	set, err := backup.Read(bytes.NewReader(ours), int64(len(ours)), backup.Options{})
	if err != nil {
		t.Fatal(err)
	}

	ids := set.FileIDs[0]
	if len(ids.Sequences) != 61 || ids.Sequences[3] != 4 || ids.Sequences[14] != 3 || ids.Sequences[27] != 1 || ids.Sequences[28] != 0 {
		t.Errorf("the file IDs: %+v", ids)
	}

	common := 0

	for name, w := range want {
		g, ok := got[name]
		if !ok {
			continue
		}

		common++

		if g.flags != w.flags || g.layout != w.layout || fmt.Sprint(g.dataFlags) != fmt.Sprint(w.dataFlags) {
			t.Errorf("%s: flags %x, %s, data %v\nVMS's: flags %x, %s, data %v", name, g.flags, g.layout, g.dataFlags, w.flags, w.layout, w.dataFlags)
		}
	}

	if common < 20 {
		t.Errorf("only %d files in both save sets", common)
	}
}

// TestBackupImageRefusals gives the image saves VMS 7.1 refused or
// changed (testdata/inc202's I03): a file specification, input or
// output, is IMGFILSPE; a selection qualifier is ignored, the whole
// volume saved; an image copy to a drive with nothing mounted is PARSE
// over DNR, the input's label its directory. /DELETE is refused
// (govax's: the probe didn't ask).
func TestBackupImageRefusals(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	sourceVolume(t, s)

	// The save sets go to a scratch directory, not the default one.
	out := `"` + filepath.Join(t.TempDir(), "x.bck") + `"`

	for _, c := range []struct{ command, status string }{
		{"BACKUP/IMAGE DUA2:[A]*.* X.BCK/SAVE_SET", "%X10A380C4"},
		{"BACKUP/IMAGE DUA2:/SINCE=TODAY X.BCK/SAVE_SET", "%X10000001"},
		{"BACKUP/IMAGE DUA2:/EXCLUDE=[A]*.* X.BCK/SAVE_SET", "%X10000001"},
		{"BACKUP/IMAGE DUA2: DUA3:", "%X10A38074"},
		{"BACKUP/IMAGE DUA2: [.I03]", "%X10A380C4"},
	} {
		got := strings.ReplaceAll(s.Run(strings.Replace(c.command, "X.BCK", out, 1)), "\r", "")
		if want := inc202Output(t, "I03", c.command); got != want {
			t.Errorf("%s:\n%s\nVMS:\n%s", c.command, got, want)
		}

		if status := s.Run("SHOW SYMBOL $STATUS"); !strings.Contains(status, c.status) {
			t.Errorf("%s: %s", c.command, status)
		}
	}

	if got := s.Run("BACKUP/IMAGE/DELETE DUA2: " + out + "/SAVE_SET"); got != "%BACKUP-F-INCONQUALS, qualifier /DELETE contradicts qualifier /IMAGE\n" {
		t.Errorf("/DELETE:\n%s", got)
	}

	if got := s.Run("BACKUP/LIST " + out + "/SAVE_SET"); !strings.Contains(got, "Image save of volume set") || !strings.Contains(got, "[]LOST.TXT;1") {
		t.Errorf("the image saved with /EXCLUDE:\n%s", got)
	}
}

// TestBackupImageTape saves the volume with BACKUP/IMAGE/RECORD to a
// reel, as testdata/inc202's I01: the backup dates recorded for every
// file, the reserved files' too, and the reel's listing with the volume
// summary.
func TestBackupImageTape(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	sourceVolume(t, s)
	initializedReel(t, s, "MUA0", "FULL01", "")

	got := s.Run("BACKUP/IMAGE/RECORD/LOG DUA2: MUA0:FULL.BCK/REWIND/LABEL=FULL01")
	if !strings.Contains(got, "%BACKUP-S-HEADCOPIED, copied DUA2:[000000]INDEXF.SYS;1 header\n") ||
		!strings.HasSuffix(got, "%BACKUP-S-COPIED, copied DUA2:[]LOST.TXT;1\n%BACKUP-I-STARTRECORD, starting backup date recording pass\n") {
		t.Errorf("the save:\n%s", got)
	}

	list := s.Run("BACKUP/LIST/FULL MUA0:FULL.BCK/REWIND")
	if !strings.Contains(list, "\nImage save of volume set\nNumber of volumes: 1\n\nVolume attributes\nStructure level:   2\nLabel:             INC202      \n") {
		t.Errorf("the listing:\n%s", list)
	}

	dates := s.Run("DIRECTORY/DATE=BACKUP DUA2:[000000]INDEXF.SYS,BITMAP.SYS,000000.DIR")
	if strings.Contains(dates, "<None specified>") || strings.Count(dates, "-20") != 3 {
		t.Errorf("the backup dates:\n%s", dates)
	}
}

// TestBackupImagePrivilege: an image save needs write access to the
// volume's INDEXF.SYS, as the manual gives it, or the volume mounted
// /NOWRITE; without either it ends with OPENIN over NOPRIV (govax's
// message: the probe ran as SYSTEM).
func TestBackupImagePrivilege(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	path := sourceVolume(t, s)
	out := filepath.Join(t.TempDir(), "x.bck")

	s.Quietly("SET UIC [300,1]", "SET PROCESS/PRIVILEGES=NOALL")

	want := "%BACKUP-F-OPENIN, error opening DUA2:[000000]INDEXF.SYS;1 as input\n-SYSTEM-F-NOPRIV, insufficient privilege or object protection violation\n"
	if got := s.Run(`BACKUP/IMAGE DUA2: "` + out + `"/SAVE_SET`); got != want {
		t.Errorf("without write access to INDEXF.SYS:\n%s", got)
	}

	s.Quietly("SET PROCESS/PRIVILEGES=ALL", "DISMOUNT/NOUNLOAD DUA2:")
	s.Run(`MOUNT/NOWRITE/CONTAINER="` + path + `" DUA2: INC202`)
	s.Quietly("SET PROCESS/PRIVILEGES=NOALL")

	if got := s.Run(`BACKUP/IMAGE DUA2: "` + out + `"/SAVE_SET`); strings.Contains(got, "OPENIN, error opening DUA2:[000000]INDEXF.SYS") {
		t.Errorf("the volume write-locked:\n%s", got)
	}
}
