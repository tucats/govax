package dclcmd_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// TestBackupLaterQualifiers: which of a later VMS's BACKUP qualifiers
// VMS 7.1 takes, each on a listing of FULL.BCK, as testdata/inc202's
// Q01 asked it. DCL refuses those VMS 7.1 hasn't, IVQUAL, and
// /FILES_SELECTED's value, NOVALU; BACKUP refuses /VOLUME on a listing,
// BADQUAL; the rest list the save set, changing nothing.
func TestBackupLaterQualifiers(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	saveSet := `"` + filepath.Join(inc202, "vax", "full.bck") + `"`

	for _, c := range []struct{ command, status string }{
		{"BACKUP/LIST/TRUNCATE FULL.BCK/SAVE_SET", "%X10000001"},
		{"BACKUP/LIST/CONVERT FULL.BCK/SAVE_SET", "%X00038240"},
		{"BACKUP/LIST/ALIAS FULL.BCK/SAVE_SET", "%X10000001"},
		{"BACKUP/LIST/NOINCREMENTAL FULL.BCK/SAVE_SET", "%X10000001"},
		{"BACKUP/LIST/HEADER_ONLY FULL.BCK/SAVE_SET", "%X00038240"},
		{"BACKUP/LIST FULL.BCK/SAVE_SET/FILES_SELECTED=X.LIS", "%X000380D0"},
		{"BACKUP/LIST FULL.BCK/SAVE_SET/INPUT_FILES", "%X00038240"},
		{"BACKUP/LIST/VOLUME=1 FULL.BCK/SAVE_SET", "%X10A380EC"},
		{"BACKUP/LIST/IGNORE=ACCESSIBILITY FULL.BCK/SAVE_SET", "%X10000001"},
		{"BACKUP/LIST FULL.BCK/SAVE_SET/OWNER_UIC=[1,4]", "%X10000001"},
		{"BACKUP/LIST/INCREMENTAL FULL.BCK/SAVE_SET", "%X10000001"},
		{"BACKUP/LIST/INITIALIZE FULL.BCK/SAVE_SET", "%X10000001"},
		{"BACKUP/LIST/PHYSICAL FULL.BCK/SAVE_SET", "%X10000001"},
	} {
		ran := strings.Replace(c.command, "FULL.BCK", saveSet, 1)

		got := strings.ReplaceAll(s.Run(ran), "\r", "")
		if want := inc202Output(t, "Q01", c.command); got != want {
			if len(got) > 300 {
				got = got[:300]
			}

			t.Errorf("%s:\n%s\nVMS's:\n%.300s", c.command, got, want)
		}

		physicalStatus(t, s, c.command, c.status)
	}
}

// TestBackupTruncateOwnerVolume: /TRUNCATE gives each restored
// sequential file the blocks its data uses (A1.TXT 1/2 in the save set,
// 1/1 on a volume of one-block clusters), a directory keeping its own;
// the output's /OWNER_UIC is its /BY_OWNER, the restored files' owner;
// and /VOLUME in an image operation is not yet supported, and BADQUAL in
// another.
func TestBackupTruncateOwnerVolume(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	set := `"` + filepath.Join(inc202, "vax", "full.bck") + `"/SAVE_SET/SELECT=[A]*.*`

	s.Quietly(`BACKUP `+set+` DUA0:[KEPT]`, `BACKUP/TRUNCATE `+set+` DUA0:[CUT]`)

	sizes := s.Run(`DIRECTORY/SIZE=ALL DUA0:[KEPT]A1.TXT,SUB.DIR,[CUT]A1.TXT,SUB.DIR`)
	for _, want := range []string{
		"Directory DUA0:[KEPT]\n\nA1.TXT;1                   1/2      \nSUB.DIR;1                  1/2      \n",
		"Directory DUA0:[CUT]\n\nA1.TXT;1                   1/1      \nSUB.DIR;1                  1/2      \n",
	} {
		if !strings.Contains(sizes, want) {
			t.Errorf("the sizes:\n%s\nwant\n%s", sizes, want)
		}
	}

	s.Quietly(`BACKUP ` + set + ` DUA0:[OWNED]/OWNER_UIC=[1,4]`)

	if owners := s.Run(`DIRECTORY/OWNER DUA0:[OWNED]A1.TXT`); !strings.Contains(owners, "A1.TXT;1             [SYSTEM]") {
		t.Errorf("the owner given:\n%s", owners)
	}

	if got, want := s.Run(`BACKUP/IMAGE/VOLUME=1 `+set+` DUA3:`), "%GOVAX-E-NOTYET, BACKUP/VOLUME is not yet supported\n"; got != want {
		t.Errorf("an image restore's /VOLUME: %q, want %q", got, want)
	}

	if got, want := s.Run(`BACKUP/VOLUME=1 `+set+` DUA0:[V]`), "%BACKUP-F-BADQUAL, qualifier /VOLUME is inconsistent with the operation type\n"; got != want {
		t.Errorf("a restore's /VOLUME: %q, want %q", got, want)
	}
}
