package rms

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tucats/ods2/filespec"
	"github.com/tucats/ods2/ondisk"
	"github.com/tucats/ods2/vmstime"
	"github.com/tucats/ods2/volume"
)

// TestNamePattern: /EXCLUDE's specifications against files' names: a
// directory given or not (none is any directory), wildcards, an omitted
// type or version, an empty type ("NOTYPE."), and the versions that mean
// every version.
func TestNamePattern(t *testing.T) {
	cases := []struct {
		pattern string
		dirs    []string
		file    string // NAME.TYP;n
		want    bool
	}{
		{"*.LIS", []string{"A"}, "X.LIS;1", true},
		{"*.LIS", []string{"A", "B"}, "X.LIS;3", true},
		{"*.LIS", nil, "X.LIS;1", true},
		{"*.LIS", []string{"A"}, "X.TXT;1", false},
		{"x.lis", []string{"a"}, "X.LIS;1", true},
		{"X", []string{"A"}, "X.ANY;2", true},
		{"%.TXT", []string{"A"}, "XY.TXT;1", false},
		{"[A]*.*", []string{"A"}, "X.TXT;1", true},
		{"[A]*.*", []string{"A", "B"}, "X.TXT;1", false},
		{"[A...]*.*", []string{"A", "B"}, "X.TXT;1", true},
		{"[*]X.TXT", []string{"B"}, "X.TXT;1", true},
		{"DUA0:[A]X.TXT", []string{"A"}, "X.TXT;1", true},
		{"X.TXT;2", []string{"A"}, "X.TXT;2", true},
		{"X.TXT;2", []string{"A"}, "X.TXT;1", false},
		{"X.TXT;-1", []string{"A"}, "X.TXT;1", true},
		{"X.TXT;0", []string{"A"}, "X.TXT;7", true},
		{"X.TXT;", []string{"A"}, "X.TXT;7", true},
		{"NOTYPE.", []string{"A"}, "NOTYPE.JOU;1", false},
		{"NOTYPE.", []string{"A"}, "NOTYPE.;1", true},
		{"*.", []string{"A"}, "X.TXT;1", false},
	}

	for _, tc := range cases {
		f := splitName(tc.dirs, tc.file)
		if _, got := ParseNamePattern(tc.pattern).Match(f.Dirs, f.Name, f.Type, f.Version); got != tc.want {
			t.Errorf("%s against %v%s: %v, want %v", tc.pattern, tc.dirs, tc.file, got, tc.want)
		}
	}
}

// TestNamePatternRelative: a relative directory is the default
// directory's, as VMS 7.1's /EXCLUDE=[.SUB] was (testdata/sel139's D47).
func TestNamePatternRelative(t *testing.T) {
	base := []string{"W", "X"}

	cases := []struct {
		pattern string
		dirs    []string
		want    bool
	}{
		{"[.SUB]*.*", []string{"W", "X", "SUB"}, true},
		{"[.SUB]*.*", []string{"SUB"}, false},
		{"[-]*.*", []string{"W"}, true},
		{"[-.Y]*.*", []string{"W", "Y"}, true},
		{"[-.-]*.*", nil, true},
		{"[A]*.*", []string{"A"}, true},
	}

	for _, tc := range cases {
		if _, got := ParseNamePatternIn(tc.pattern, base).Match(tc.dirs, "F", "TXT", "1"); got != tc.want {
			t.Errorf("%s against %v: %v, want %v", tc.pattern, tc.dirs, got, tc.want)
		}
	}
}

// splitName is a file's name, NAME.TYP;n, in dirs, as a SelectFile.
func splitName(dirs []string, file string) SelectFile {
	f := SelectFile{Dirs: dirs}

	nameType, version, _ := strings.Cut(file, ";")
	f.Name, f.Type, _ = strings.Cut(nameType, ".")
	f.Version = version

	return f
}

// TestFileSelectionSelects: /BY_OWNER with wildcards, /SINCE and /BEFORE
// on each date kind, and a date never set (0), which is before every
// time and since none.
func TestFileSelectionSelects(t *testing.T) {
	file := SelectFile{
		Dirs: []string{"A"}, Name: "X", Type: "TXT", Version: "1",
		Owner:   0o200<<16 | 0o201,
		Created: 1000, Revised: 3000, Expires: 0, Backup: 2000,
	}

	owner := func(g, m uint16, anyG, anyM bool) *OwnerPattern {
		return &OwnerPattern{Group: g, Member: m, AnyGroup: anyG, AnyMember: anyM}
	}

	cases := []struct {
		name string
		sel  FileSelection
		want bool
	}{
		{"nothing given", FileSelection{}, true},
		{"its owner", FileSelection{Owner: owner(0o200, 0o201, false, false)}, true},
		{"another owner", FileSelection{Owner: owner(1, 4, false, false)}, false},
		{"its group, any member", FileSelection{Owner: owner(0o200, 0, false, true)}, true},
		{"any group, another member", FileSelection{Owner: owner(0, 4, true, false)}, false},
		{"created since, the default", FileSelection{Since: 1000}, true},
		{"created since, later", FileSelection{Since: 1001}, false},
		{"created before", FileSelection{Before: 1001}, true},
		{"created before, the same time", FileSelection{Before: 1000}, false},
		{"modified since", FileSelection{Since: 2500, Date: DateModified}, true},
		{"modified before", FileSelection{Before: 2500, Date: DateModified}, false},
		{"backed up between", FileSelection{Since: 1500, Before: 2500, Date: DateBackup}, true},
		{"never expires, before", FileSelection{Before: 1, Date: DateExpired}, false},
		{"never expires, since", FileSelection{Since: 1, Date: DateExpired}, false},
		{"never expires, before, BACKUP's rule", FileSelection{Before: 1, Date: DateExpired, NeverSetBefore: true}, true},
		{"never expires, since, BACKUP's rule", FileSelection{Since: 1, Date: DateExpired, NeverSetBefore: true}, false},
		{"excluded", FileSelection{Exclude: []NamePattern{ParseNamePattern("*.TXT")}}, false},
		{"another excluded", FileSelection{Exclude: []NamePattern{ParseNamePattern("*.LIS")}}, true},
	}

	for _, tc := range cases {
		if got := tc.sel.Selects(file); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

// newSelectionTestSession is a session on a volume with three files whose
// owners and dates differ: [A]X.TXT ([1,4], created 100, revised 500),
// [A]Y.LIS ([200,201], 200, 200), [B]Z.TXT ([200,201], 300, 300).
func newSelectionTestSession(t *testing.T) (*Session, *volume.Volume) {
	t.Helper()

	s, vol := newCopyTestSession(t)

	for _, dir := range []string{"A", "B"} {
		if _, err := s.CreateDirectory("DUA0:["+dir+"]", CreateDirectoryOptions{}); err != nil {
			t.Fatalf("CreateDirectory [%s]: %v", dir, err)
		}
	}

	// Each file's owner and creation and revision dates.
	files := []struct {
		dirs             []string
		name             string
		owner            uint32
		created, revised int64
	}{
		{[]string{"A"}, "X.TXT", 1<<16 | 4, 100, 500},
		{[]string{"A"}, "Y.LIS", 0o200<<16 | 0o201, 200, 200},
		{[]string{"B"}, "Z.TXT", 0o200<<16 | 0o201, 300, 300},
	}

	for _, f := range files {
		spec := "DUA0:[" + f.dirs[0] + "]" + f.name
		if _, err := s.CreateRecordFile(FileLocation{Name: spec}, TextRecords, [][]byte{[]byte("x")}); err != nil {
			t.Fatalf("creating %s: %v", spec, err)
		}

		err := volume.UpdateHeader(openEntry(t, vol, f.dirs, f.name), func(h *ondisk.FileHeader, id *ondisk.Ident) {
			h.Owner = ondisk.Uic{Group: uint16(f.owner >> 16), Member: uint16(f.owner)}
			id.CreationDate = vmstime.VMSTime(f.created)
			id.RevisionDate = vmstime.VMSTime(f.revised)
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	return s, vol
}

// TestSelectMatches: a search's matches on a volume, filtered by names,
// owners, and the dates read from each file's header.
func TestSelectMatches(t *testing.T) {
	s, vol := newSelectionTestSession(t)

	matches, err := s.globChecked(vol, filespec.Spec{Dirs: []string{"*"}, Name: "*", Type: "*", Version: "*"})
	if err != nil || len(matches) != 3 {
		t.Fatalf("glob [*]*.*;*: %d matches, %v", len(matches), err)
	}

	cases := []struct {
		name string
		sel  FileSelection
		want []string
	}{
		{"nothing given", FileSelection{}, []string{"[A]X.TXT;1", "[A]Y.LIS;1", "[B]Z.TXT;1"}},
		{"/EXCLUDE=*.LIS", FileSelection{Exclude: []NamePattern{ParseNamePattern("*.LIS")}}, []string{"[A]X.TXT;1", "[B]Z.TXT;1"}},
		{"/EXCLUDE=[B]*.*", FileSelection{Exclude: []NamePattern{ParseNamePattern("[B]*.*")}}, []string{"[A]X.TXT;1", "[A]Y.LIS;1"}},
		{"/BY_OWNER=[200,201]", FileSelection{Owner: &OwnerPattern{Group: 0o200, Member: 0o201}}, []string{"[A]Y.LIS;1", "[B]Z.TXT;1"}},
		{"/SINCE (created)", FileSelection{Since: 200}, []string{"[A]Y.LIS;1", "[B]Z.TXT;1"}},
		{"/BEFORE/MODIFIED", FileSelection{Before: 400, Date: DateModified}, []string{"[A]Y.LIS;1", "[B]Z.TXT;1"}},
		{"/SINCE/MODIFIED/EXCLUDE", FileSelection{Since: 300, Date: DateModified, Exclude: []NamePattern{ParseNamePattern("Z")}}, []string{"[A]X.TXT;1"}},
	}

	for _, tc := range cases {
		var got []string
		for _, m := range selectMatches(vol, matches, tc.sel) {
			got = append(got, m.String())
		}

		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestDirectorySelection: DIRECTORY lists only the files its selection
// takes, and nothing selected is nothing found.
func TestDirectorySelection(t *testing.T) {
	s, _ := newSelectionTestSession(t)

	list := func(sel FileSelection) (string, bool) {
		t.Helper()

		text, found, err := s.Directory("DUA0:[*]*.*;*", DirectoryOptions{NoHeading: true, NoTrailing: true, Selection: sel})
		if err != nil {
			t.Fatalf("Directory: %v", err)
		}

		return text, found
	}

	if text, found := list(FileSelection{Owner: &OwnerPattern{Group: 0o200, Member: 0o201}, Exclude: []NamePattern{ParseNamePattern("*.LIS")}}); !found || text != "DUA0:[B]Z.TXT;1\n" {
		t.Errorf("/BY_OWNER/EXCLUDE: %q, %v", text, found)
	}

	if text, found := list(FileSelection{Since: 1000}); found || text != "" {
		t.Errorf("/SINCE after every file: %q, %v", text, found)
	}
}

// TestTypeSelected: TYPE of a wildcard types the files selected; a name
// whose one file isn't selected is not found.
func TestTypeSelected(t *testing.T) {
	s, _ := newSelectionTestSession(t)

	text, err := s.TypeSelected("DUA0:[*]*.TXT", FileSelection{Before: 200})
	if err != nil || text != " \nDUA0:[A]X.TXT;1\n \nx\n" {
		t.Errorf("/BEFORE: %q, %v", text, err)
	}

	var notFound *NotFoundError
	if _, err := s.TypeSelected("DUA0:[B]Z.TXT", FileSelection{Exclude: []NamePattern{ParseNamePattern("Z.TXT")}}); !errors.As(err, &notFound) {
		t.Errorf("/EXCLUDE of the one file: %v, want NotFoundError", err)
	}
}

// TestHostSelectFile: a host file's name and type are its base name's,
// and its modification time is every one of its dates.
func TestHostSelectFile(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "notes.txt")
	if err := os.WriteFile(path, []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	when := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	if err := os.Chtimes(path, when, when); err != nil {
		t.Fatal(err)
	}

	a, err := NewSession(NewMountTable()).HostStat(path)
	if err != nil {
		t.Fatal(err)
	}

	f := HostSelectFile(a, 0o200<<16|0o201)
	v := uint64(vmstime.FromTime(when))

	if f.Name != "NOTES" || f.Type != "TXT" || f.Owner != 0o200<<16|0o201 || f.Created != v || f.Backup != v || f.Expires != v || f.Revised != v {
		t.Errorf("HostSelectFile: %+v", f)
	}

	if (FileSelection{Since: v + 1}).Selects(f) || !(FileSelection{Before: v + 1, Date: DateBackup}).Selects(f) {
		t.Error("the modification time isn't every date")
	}
}

// TestDeleteSelected: DELETE removes only the files its selection takes,
// and an element with nothing selected is nothing found.
func TestDeleteSelected(t *testing.T) {
	s, _ := newSelectionTestSession(t)

	sel := FileSelection{Owner: &OwnerPattern{Group: 0o200, Member: 0o201}, Exclude: []NamePattern{ParseNamePattern("*.LIS")}}

	deleted, err := s.DeleteSelected("DUA0:[*]*.*;*", sel)
	if err != nil || len(deleted) != 1 || deleted[0].Full != "DUA0:[B]Z.TXT;1" {
		t.Fatalf("/BY_OWNER/EXCLUDE: %+v, %v", deleted, err)
	}

	var notFound *NotFoundError
	if _, err := s.DeleteSelected("DUA0:[A]*.*;*", FileSelection{Since: 1000}); !errors.As(err, &notFound) {
		t.Errorf("/SINCE after every file: %v, want NotFoundError", err)
	}

	text, _, err := s.Directory("DUA0:[*]*.*;*", DirectoryOptions{NoHeading: true, NoTrailing: true})
	if err != nil || text != "DUA0:[A]X.TXT;1\nDUA0:[A]Y.LIS;1\n" {
		t.Errorf("left: %q, %v", text, err)
	}
}

// TestPurgeSelected: PURGE counts as VMS 7.1's did (testdata/sel139's
// P01 to P08): the newest version always counts toward /KEEP, an older
// one only if the selection takes it, and a version left out is never
// deleted; the versions go newest first.
func TestPurgeSelected(t *testing.T) {
	s, vol := newSelectionTestSession(t)

	// [A]V.DAT;1 through ;4, created at 100, 200, 300, and 400.
	for v := int64(1); v <= 4; v++ {
		if _, err := s.CreateRecordFile(FileLocation{Name: "DUA0:[A]V.DAT"}, TextRecords, [][]byte{[]byte("v")}); err != nil {
			t.Fatal(err)
		}

		err := volume.UpdateHeader(openEntry(t, vol, []string{"A"}, "V.DAT"), func(_ *ondisk.FileHeader, id *ondisk.Ident) {
			id.CreationDate = vmstime.VMSTime(100 * v)
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	if purged, err := s.PurgeSelected("DUA0:[A]V.DAT", 1, FileSelection{Exclude: []NamePattern{ParseNamePattern("V.DAT")}}); err != nil || len(purged) != 0 {
		t.Errorf("/EXCLUDE of the name: %+v, %v", purged, err)
	}

	// /KEEP=2/BEFORE=350: ;4 counts (the newest), ;3 counts (selected),
	// so ;2 and ;1 go, ;2 first.
	purged, err := s.PurgeSelected("DUA0:[A]V.DAT", 2, FileSelection{Before: 350})
	if err != nil || len(purged) != 2 || purged[0].Version != 2 || purged[1].Version != 1 {
		t.Fatalf("/BEFORE: %+v, %v", purged, err)
	}

	text, _, err := s.Directory("DUA0:[A]V.DAT;*", DirectoryOptions{NoHeading: true, NoTrailing: true})
	if err != nil || text != "DUA0:[A]V.DAT;4\nDUA0:[A]V.DAT;3\n" {
		t.Errorf("left: %q, %v", text, err)
	}

	// /KEEP=1 with the newest left out: it still counts, so ;3 goes.
	purged, err = s.PurgeSelected("DUA0:[A]V.DAT", 1, FileSelection{Exclude: []NamePattern{ParseNamePattern("V.DAT;4")}})
	if err != nil || len(purged) != 1 || purged[0].Version != 3 {
		t.Errorf("/EXCLUDE of the newest: %+v, %v", purged, err)
	}
}

// TestCopySelected: COPY copies only the input files its selection takes,
// in each direction; nothing selected is nothing found, and a host input
// not selected is a host file not found.
func TestCopySelected(t *testing.T) {
	s, _ := newSelectionTestSession(t)

	byOwner := CopyOptions{Selection: FileSelection{Owner: &OwnerPattern{Group: 0o200, Member: 0o201}}}

	results, err := s.Copy("DUA0:[A]*.*", false, "DUA0:[B]", false, byOwner)
	if err != nil || len(results) != 1 || !strings.Contains(results[0].Source, "Y.LIS") {
		t.Fatalf("volume to volume /BY_OWNER: %+v, %v", results, err)
	}

	var notFound *NotFoundError
	if _, err := s.Copy("DUA0:[A]*.*", false, "DUA0:[B]", false, CopyOptions{Selection: FileSelection{Since: 1000}}); !errors.As(err, &notFound) {
		t.Errorf("nothing selected: %v, want NotFoundError", err)
	}

	hostDir := t.TempDir()

	results, err = s.Copy("DUA0:[*]*.TXT", false, hostDir, true, CopyOptions{Selection: FileSelection{Before: 200}})
	if err != nil || len(results) != 1 || !strings.Contains(results[0].Source, "X.TXT") {
		t.Fatalf("volume to host /BEFORE: %+v, %v", results, err)
	}

	hostPath := filepath.Join(hostDir, "notes.txt")
	if err := os.WriteFile(hostPath, []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	future := uint64(vmstime.FromTime(time.Now().Add(time.Hour)))

	if _, err := s.Copy(hostPath, true, "DUA0:[B]", false, CopyOptions{Selection: FileSelection{Since: future}}); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("host input not selected: %v, want ErrNotExist", err)
	}

	if results, err := s.Copy(hostPath, true, "DUA0:[B]", false, CopyOptions{Selection: FileSelection{Before: future}}); err != nil || len(results) != 1 {
		t.Errorf("host input selected: %+v, %v", results, err)
	}
}

// TestRenameSelected: RENAME renames only the input files its selection
// takes, and an input with none selected is RMS$_FNF.
func TestRenameSelected(t *testing.T) {
	s, _ := newSelectionTestSession(t)

	results := s.Rename([]string{"DUA0:[A]*.*;*"}, "DUA0:[B]*.OLD", RenameOptions{
		NewVersion: true,
		Selection:  FileSelection{Exclude: []NamePattern{ParseNamePattern("X.TXT")}},
	})
	if len(results) != 1 || !results[0].OK() || results[0].New != "DUA0:[B]Y.OLD;1" {
		t.Fatalf("/EXCLUDE: %+v", results)
	}

	results = s.Rename([]string{"DUA0:[A]*.*;*"}, "DUA0:[B]", RenameOptions{Selection: FileSelection{Since: 1000}})
	if len(results) != 1 || results[0].Status != rmsFileNotFound || results[0].Stage != RenameSearching {
		t.Errorf("nothing selected: %+v", results)
	}
}

// TestRenameRelativeOutput: a relative directory in RENAME's output
// applies to the default directory, not the old file's (VMS 7.1:
// testdata/edt171's C06, RENAME [.LIB]EDTSYS.EDT [.LIB]EDTSYS1.EDT); a
// missing directory is still the old file's.
func TestRenameRelativeOutput(t *testing.T) {
	s, _ := newSelectionTestSession(t)

	if _, err := s.CreateDirectory("DUA0:[A.SUB]", CreateDirectoryOptions{}); err != nil {
		t.Fatal(err)
	}

	if _, err := s.CreateRecordFile(FileLocation{Name: "DUA0:[A.SUB]R.TXT"}, TextRecords, [][]byte{[]byte("x")}); err != nil {
		t.Fatal(err)
	}

	if err := s.SetDefault("DUA0:[A]"); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct{ in, out, want string }{
		{"[.SUB]R.TXT", "[.SUB]S.TXT", "DUA0:[A.SUB]S.TXT;1"},
		{"[.SUB]S.TXT", "T.TXT", "DUA0:[A.SUB]T.TXT;1"},
		{"[.SUB]T.TXT", "[]U.TXT", "DUA0:[A]U.TXT;1"},
		{"U.TXT", "[-.B]V.TXT", "DUA0:[B]V.TXT;1"},
	} {
		results := s.Rename([]string{tc.in}, tc.out, RenameOptions{NewVersion: true})
		if len(results) != 1 || !results[0].OK() || results[0].New != tc.want {
			t.Errorf("RENAME %s %s: %+v, want %s", tc.in, tc.out, results, tc.want)
		}
	}
}

// TestJobFilesSelected: SUBMIT's job files are the files the selection
// chooses, in $SEARCH's order; a spec whose files it all leaves out is
// RMS$_FNF with the spec's expanded name, as one that names none.
func TestJobFilesSelected(t *testing.T) {
	s, _ := newSelectionTestSession(t)

	names := func(files []JobFile) []string {
		var out []string
		for _, f := range files {
			out = append(out, f.Name)
		}

		return out
	}

	files, err := s.JobFilesSelected("DUA0:[*]*.*", FileSelection{Since: 200, Date: DateModified})
	if got := names(files); err != nil || strings.Join(got, " ") != "DUA0:[A]X.TXT;1 DUA0:[A]Y.LIS;1 DUA0:[B]Z.TXT;1" {
		t.Errorf("/SINCE/MODIFIED: %v, %v", got, err)
	}

	files, err = s.JobFilesSelected("DUA0:[*]*.*", FileSelection{Since: 200})
	if got := names(files); err != nil || strings.Join(got, " ") != "DUA0:[A]Y.LIS;1 DUA0:[B]Z.TXT;1" {
		t.Errorf("/SINCE (created): %v, %v", got, err)
	}

	files, err = s.JobFilesSelected("DUA0:[A]*.*", FileSelection{Exclude: []NamePattern{ParseNamePattern("*.LIS")}})
	if got := names(files); err != nil || strings.Join(got, " ") != "DUA0:[A]X.TXT;1" {
		t.Errorf("/EXCLUDE=*.LIS: %v, %v", got, err)
	}

	// Nothing selected: no file, and no failure (the job's, if no element
	// gives one: corevms.ErrNoFileSelected).
	if files, err := s.JobFilesSelected("DUA0:[B]*.*", FileSelection{Owner: &OwnerPattern{Group: 1, Member: 4}}); err != nil || len(files) != 0 {
		t.Errorf("nothing selected: %v, %v, want none and no error", files, err)
	}

	var fileErr *DCLFileError
	if _, err := s.JobFilesSelected("DUA0:[B]NONE.*", FileSelection{Owner: &OwnerPattern{Group: 1, Member: 4}}); !errors.As(err, &fileErr) || fileErr.Status != rmsFileNotFound {
		t.Errorf("nothing found: %v, want RMS$_FNF", err)
	}
}

// TestConfirmer: /CONFIRM's answers. A nil Confirmer takes every file;
// YES takes one, NO passes one over, ALL takes the rest unasked, and QUIT
// passes over the rest unasked, Quit reporting it.
func TestConfirmer(t *testing.T) {
	var nilConfirm *Confirmer
	if !nilConfirm.Confirm("DELETE X") || nilConfirm.Quit() || nilConfirm.Reports() {
		t.Error("a nil Confirmer: want every file taken, no quit, no reports")
	}

	for _, tc := range []struct {
		replies []ConfirmReply
		want    string // what the five files' questions came to: T taken, - passed over
		asked   int
		quit    bool
	}{
		{[]ConfirmReply{ConfirmYes, ConfirmNo, ConfirmYes, ConfirmNo, ConfirmNo}, "T-T--", 5, false},
		{[]ConfirmReply{ConfirmNo, ConfirmAll}, "-TTTT", 2, false},
		{[]ConfirmReply{ConfirmYes, ConfirmQuit}, "T----", 2, true},
	} {
		asked := 0
		c := &Confirmer{Ask: func(string) ConfirmReply {
			asked++

			return tc.replies[asked-1]
		}}

		got := ""

		for range 5 {
			if c.Confirm("DELETE X") {
				got += "T"
			} else {
				got += "-"
			}
		}

		if got != tc.want || asked != tc.asked || c.Quit() != tc.quit {
			t.Errorf("%v: %s, asked %d, quit %v; want %s, %d, %v", tc.replies, got, asked, c.Quit(), tc.want, tc.asked, tc.quit)
		}
	}
}

// TestDeleteConfirmed: DELETE asks about each file selected, with its
// full name, deletes those taken, and reports each to Acted as it goes;
// QUIT ends a list of specifications.
func TestDeleteConfirmed(t *testing.T) {
	s, _ := newSelectionTestSession(t)

	var asked, acted []string

	replies := []ConfirmReply{ConfirmNo, ConfirmYes, ConfirmQuit}
	c := &Confirmer{
		Ask: func(q string) ConfirmReply {
			asked = append(asked, q)

			return replies[len(asked)-1]
		},
		Acted: func(r any) { acted = append(acted, r.(DeletedFile).Full) },
	}

	results := s.DeleteList([]string{"DUA0:[A]*.*;*", "DUA0:[B]*.*;*", "DUA0:[A]*.*;*"}, FileSelection{Confirm: c})

	wantAsked := []string{"DELETE DUA0:[A]X.TXT;1", "DELETE DUA0:[A]Y.LIS;1", "DELETE DUA0:[B]Z.TXT;1"}
	if !slices.Equal(asked, wantAsked) || !slices.Equal(acted, []string{"DUA0:[A]Y.LIS;1"}) {
		t.Errorf("asked %q, acted %q", asked, acted)
	}

	if len(results) != 2 || results[1].Err != nil || len(results[1].Deleted) != 0 {
		t.Errorf("results %+v: want the third specification not tried", results)
	}
}
