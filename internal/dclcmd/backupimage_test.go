package dclcmd_test

import (
	"path/filepath"
	"strings"
	"testing"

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
