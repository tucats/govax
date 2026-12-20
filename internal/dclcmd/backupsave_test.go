package dclcmd

import (
	"testing"

	"github.com/tucats/govax/internal/backup"
	"github.com/tucats/govax/internal/rms"
)

// TestRecordedCommand: the command a save set's summary records, as VMS
// recorded B69COM.BCK's (its /COMMENT's quotes gone) and bck196's E1.BCK
// and E2.BCK (no blank before a "/").
func TestRecordedCommand(t *testing.T) {
	cases := []struct{ line, want string }{
		{`BACKUP [B69...]*.* [SETS]B69COM.BCK/SAVE_SET/COMMENT="Phase 69's probe, with a comment"`,
			"BACKUP [B69...]*.* [SETS]B69COM.BCK/SAVE_SET/COMMENT=Phase 69's probe, with a comment"},
		{"$ backup/log  [b69]*.*\t[sets]x.bck/save", "BACKUP/LOG [B69]*.* [SETS]X.BCK/SAVE"},
		{`BACKUP A.TXT "./x.bck"/SAVE`, "BACKUP A.TXT ./x.bck/SAVE"},
		{`BACKUP A.TXT X.BCK/SAVE/COMMENT="say ""hi"""`, `BACKUP A.TXT X.BCK/SAVE/COMMENT=say "hi"`},
		// testdata/bck196's E02, and E01 as DCL joined its lines.
		{"BACKUP   [.T196]A.TXT    E2.BCK/SAVE_SET/BLOCK_SIZE=8192   /COMMENT=lower_case",
			"BACKUP [.T196]A.TXT E2.BCK/SAVE_SET/BLOCK_SIZE=8192/COMMENT=LOWER_CASE"},
		{`BACKUP [.T196]A.TXT E1.BCK/SAVE_SET/BLOCK_SIZE=8192     /COMMENT="Mixed Case,  two blanks, a ""quote"""`,
			`BACKUP [.T196]A.TXT E1.BCK/SAVE_SET/BLOCK_SIZE=8192/COMMENT=Mixed Case,  two blanks, a "quote"`},
		// A blank inside quotes before a "/" stays.
		{`BACKUP A.TXT X.BCK/SAVE/COMMENT="a /b"`, "BACKUP A.TXT X.BCK/SAVE/COMMENT=a /b"},
	}

	for _, tc := range cases {
		if got := recordedCommand(tc.line); got != tc.want {
			t.Errorf("%s:\n got %s\nwant %s", tc.line, got, tc.want)
		}
	}
}

// TestStickyDefaults: an input list's elements take the device and
// directory before them.
func TestStickyDefaults(t *testing.T) {
	cases := []struct{ spec, previous, want string }{
		{"PI.*", "[B69]TEXT.TXT", "[B69]PI.*"},
		{"PI.*", "DUA1:[B69.SUB1]A.TXT", "DUA1:[B69.SUB1]PI.*"},
		{"PI.*", "DUA1:A.TXT", "DUA1:PI.*"},
		{"[X]PI.*", "[B69]TEXT.TXT", "[X]PI.*"},
		{"DUA2:PI.*", "[B69]TEXT.TXT", "DUA2:PI.*"},
		{"PI.*", "", "PI.*"},
		{"PI.*", "TEXT.TXT", "PI.*"},
	}

	for _, tc := range cases {
		if got := stickyDefaults(tc.spec, tc.previous); got != tc.want {
			t.Errorf("%q after %q: %q, want %q", tc.spec, tc.previous, got, tc.want)
		}
	}
}

// TestSaveFilter: /BY_OWNER (with wildcards), /SINCE and /BEFORE on each
// date, /BACKUP's rule for a file never backed up, and /EXCLUDE, which
// never excludes a directory file.
func TestSaveFilter(t *testing.T) {
	const system = 1<<16 | 4

	owned := backup.Attributes{Name: "[B69]OWNED.TXT;1", Owner: 0o200<<16 | 0o201, Revised: 2000, Created: 1000}
	plain := backup.Attributes{Name: "[B69]TEXT.TXT;1", Owner: system, Revised: 3000, Created: 1000, Backup: 2500}
	dir := backup.Attributes{Name: "[B69]SUB1.DIR;1", Owner: system, Characteristics: backup.CharDirectory}

	byOwner := func(text string) saveFilter {
		p, err := parseUICPattern(text, system, nil)
		if err != nil {
			t.Fatalf("%q: %v", text, err)
		}

		return saveFilter{sel: rms.FileSelection{Owner: &p}}
	}

	// dated is a filter on dates, the date kind's default BACKUP's own,
	// /MODIFIED.
	dated := func(since, before uint64, date rms.DateKind) saveFilter {
		return saveFilter{sel: rms.FileSelection{Since: since, Before: before, Date: date, NeverSetBefore: true}}
	}

	excluding := func(pattern string) saveFilter {
		return saveFilter{sel: rms.FileSelection{Exclude: []rms.NamePattern{rms.ParseNamePattern(pattern)}}}
	}

	cases := []struct {
		name   string
		filter saveFilter
		file   backup.Attributes
		want   bool
	}{
		{"own UIC, other's file", byOwner(""), owned, false},
		{"own UIC, own file", byOwner(""), plain, true},
		{"[200,201]", byOwner("[200,201]"), owned, true},
		{"[200,*]", byOwner("[200,*]"), owned, true},
		{"[*,4]", byOwner("[*,4]"), owned, false},
		{"since, modified", dated(2500, 0, rms.DateModified), plain, true},
		{"since, modified, older", dated(2500, 0, rms.DateModified), owned, false},
		{"before, created", dated(0, 1500, rms.DateCreated), plain, true},
		{"since, backup, never", dated(1, 0, rms.DateBackup), owned, false},
		{"before, backup, never", dated(0, 1, rms.DateBackup), owned, true},
		{"before, backup, later", dated(0, 2000, rms.DateBackup), plain, false},
		{"excluded", excluding("*.TXT"), plain, false},
		{"directory not excluded", excluding("*.DIR"), dir, true},
	}

	for _, tc := range cases {
		if got := tc.filter.takes(tc.file); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}

	if _, err := parseUICPattern("[1,9]", system, nil); err == nil {
		t.Error("[1,9]: no error for a member that isn't octal")
	}
}

// TestSaveSetName: the name a save set records, from its file's.
func TestSaveSetName(t *testing.T) {
	for full, want := range map[string]string{
		"DUA1:[SETS]B69.BCK;1": "B69.BCK",
		"DUA1:B69.BCK;12":      "B69.BCK",
		"/tmp/out/pi.bck":      "PI.BCK",
	} {
		if got := saveSetName(full, full[0] == '/'); got != want {
			t.Errorf("%s: %q, want %q", full, got, want)
		}
	}
}
